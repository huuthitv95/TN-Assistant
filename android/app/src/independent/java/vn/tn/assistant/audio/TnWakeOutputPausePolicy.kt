package vn.tn.assistant.audio

/**
 * Tracks nested, idempotently releasable pauses held while TN owns the microphone.
 *
 * A returned read is admitted through [withProcessing]. If output requests a
 * pause after admission, that lease stays pending until the processing section
 * ends. This avoids blocking the UI thread while still making pause activation
 * a boundary: no lease becomes active in the middle of wake/VAD/endpoint or
 * utterance processing.
 */
internal class TnWakeOutputPauseLeases {
    private enum class LeaseState { PENDING, ACTIVE, CLOSED }

    private val monitor = Any()
    private val pendingLeases = LinkedHashSet<Lease>()
    private var activeLeases = 0
    private var processing = false
    private var processingProducedCandidate = false
    private var admissionPending = false
    private var processingInvalidated = false

    val activeCount: Int
        get() = synchronized(monitor) { activeLeases }

    /** True when output has paused, or has invalidated an admitted turn. */
    val turnInvalidated: Boolean
        get() = synchronized(monitor) {
            activeLeases > 0 || pendingLeases.isNotEmpty() || processingInvalidated
        }

    fun acquire(): AutoCloseable = synchronized(monitor) {
        Lease().also { lease ->
            if (processing) {
                lease.state = LeaseState.PENDING
                pendingLeases += lease
                processingInvalidated = true
            } else {
                lease.state = LeaseState.ACTIVE
                activeLeases++
                if (admissionPending) processingInvalidated = true
            }
        }
    }

    /** Runs one returned-read section, or rejects it when a pause is active/pending. */
    fun withProcessing(block: () -> Unit): Boolean {
        synchronized(monitor) {
            if (processing || pendingLeases.isNotEmpty() || admissionPending ||
                TnWakeReadPausePolicy.discardReturnedBlock(activeLeases)
            ) return false
            processingInvalidated = false
            processingProducedCandidate = false
            admissionPending = false
            processing = true
        }
        return try {
            block()
            true
        } finally {
            finishProcessing()
        }
    }

    /** Marks that the current processing section produced a candidate for admission. */
    fun markCandidate() = synchronized(monitor) {
        if (processing) {
            processingProducedCandidate = true
            admissionPending = true
        }
    }

    /** Clears invalidation left by a processing section that produced no candidate. */
    fun clearCandidateBoundary() = synchronized(monitor) {
        if (!processingProducedCandidate) processingInvalidated = false
        processingProducedCandidate = false
        admissionPending = false
    }

    /**
     * Atomically admits the candidate built by [withProcessing]. The permit keeps
     * the turn's processing section linearized with [acquire]: a pause observed
     * here invalidates the candidate, while a pause acquired after this point is
     * subsequent to admission and is handled by the turn's cancellation checks.
     */
    fun tryAdmit(): ProcessingPermit? = synchronized(monitor) {
        if (processing || pendingLeases.isNotEmpty() ||
            TnWakeReadPausePolicy.discardReturnedBlock(activeLeases) ||
            processingInvalidated
        ) {
            admissionPending = false
            processingInvalidated = false
            return null
        }
        admissionPending = false
        processing = true
        processingInvalidated = false
        ProcessingPermit()
    }

    private fun finishProcessing(candidateAdmissionPending: Boolean = false) {
        synchronized(monitor) {
            processing = false
            admissionPending = processingProducedCandidate || candidateAdmissionPending
            processingProducedCandidate = false
            pendingLeases.forEach {
                it.state = LeaseState.ACTIVE
                activeLeases++
            }
            pendingLeases.clear()
        }
    }

    internal inner class ProcessingPermit : AutoCloseable {
        private var closed = false
        private var operationsInFlight = 0

        /** True when this permit is still admitted and no pause or close has invalidated it. */
        fun isStillAdmitted(): Boolean = synchronized(monitor) {
            processing && !closed && pendingLeases.isEmpty() &&
                !TnWakeReadPausePolicy.discardReturnedBlock(activeLeases) &&
                !processingInvalidated
        }

        /**
         * Runs [block] only while this permit is still admitted. The admission check and
         * the increment of [operationsInFlight] happen under the same monitor. That
         * increment is the operation-start linearization point: a pause ordered after it
         * invalidates subsequent operations but cannot cancel this callback. Slow work
         * runs after the monitor is released. Returns the block's result, or null when
         * admission was rejected.
         */
        fun <T> runIfAdmittedResult(block: () -> T): T? {
            synchronized(monitor) {
                if (!processing || closed || pendingLeases.isNotEmpty() ||
                    TnWakeReadPausePolicy.discardReturnedBlock(activeLeases) ||
                    processingInvalidated
                ) return null
                operationsInFlight++
            }
            return try {
                block()
            } finally {
                synchronized(monitor) {
                    operationsInFlight--
                    if (closed && operationsInFlight == 0) finishProcessing()
                }
            }
        }

        /** Runs [block] only while admitted; returns whether admission succeeded. */
        fun runIfAdmitted(block: () -> Unit): Boolean = runIfAdmittedResult(block) != null

        override fun close() {
            synchronized(monitor) {
                if (closed) return
                closed = true
                // An operation that has crossed the linearization point runs to
                // completion; close only prevents subsequent operations and finalizes the
                // processing section when no callback remains in flight.
                if (operationsInFlight == 0) finishProcessing()
            }
        }
    }

    private inner class Lease : AutoCloseable {
        var state = LeaseState.CLOSED

        override fun close() {
            synchronized(monitor) {
                when (state) {
                    LeaseState.PENDING -> pendingLeases.remove(this)
                    LeaseState.ACTIVE -> activeLeases--
                    LeaseState.CLOSED -> return
                }
                state = LeaseState.CLOSED
            }
        }
    }
}

/** Pure lease-count policy used while the lease monitor is held. */
internal object TnWakeReadPausePolicy {
    fun discardReturnedBlock(activePauseCount: Int): Boolean = activePauseCount > 0
}
