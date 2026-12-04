package vn.tn.assistant.audio

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

/** Pure pause/read policy tests; Android AudioRecord and the listener thread are not exercised here. */
class TnWakeOutputPausePolicyTest {
    @Test
    fun anInFlightReadReturningAfterPauseIsDiscardedBeforeProcessing() {
        val pauses = TnWakeOutputPauseLeases()
        val readStarted = CountDownLatch(1)
        val allowReadReturn = CountDownLatch(1)
        val returned = CountDownLatch(1)
        val processed = AtomicBoolean(false)
        val read = Thread {
            readStarted.countDown()
            check(allowReadReturn.await(5, TimeUnit.SECONDS))
            if (!TnWakeReadPausePolicy.discardReturnedBlock(pauses.activeCount)) processed.set(true)
            returned.countDown()
        }
        read.start()
        assertTrue(readStarted.await(5, TimeUnit.SECONDS))
        val lease = pauses.acquire()
        try {
            allowReadReturn.countDown()
            assertTrue(returned.await(5, TimeUnit.SECONDS))
            assertFalse("A block returned while paused must not reach wake/VAD/endpoint processing", processed.get())
        } finally {
            lease.close()
            read.join(5000)
        }
        assertFalse(TnWakeReadPausePolicy.discardReturnedBlock(pauses.activeCount))
    }

    @Test
    fun nestedPauseLeasesRemainActiveUntilEveryLeaseCloses() {
        val pauses = TnWakeOutputPauseLeases()
        val first = pauses.acquire()
        val second = pauses.acquire()

        assertEquals(2, pauses.activeCount)
        first.close()
        first.close()
        assertEquals(1, pauses.activeCount)
        assertTrue(TnWakeReadPausePolicy.discardReturnedBlock(pauses.activeCount))

        second.close()
        second.close()
        assertEquals(0, pauses.activeCount)
        assertFalse(TnWakeReadPausePolicy.discardReturnedBlock(pauses.activeCount))
    }

    @Test
    fun pauseAcquiredDuringCandidateConstructionRejectsBeforeProcess() {
        val pauses = TnWakeOutputPauseLeases()
        val candidateStarted = CountDownLatch(1)
        val allowCandidateReturn = CountDownLatch(1)
        var candidate: String? = null
        val read = Thread {
            pauses.withProcessing {
                candidateStarted.countDown()
                check(allowCandidateReturn.await(5, TimeUnit.SECONDS))
                candidate = "utterance"
            }
        }
        read.start()
        assertTrue(candidateStarted.await(5, TimeUnit.SECONDS))
        val lease = pauses.acquire()
        try {
            allowCandidateReturn.countDown()
            read.join(5000)
            assertEquals("utterance", candidate)
            val permit = pauses.tryAdmit()
            assertEquals("A pause during construction must discard the candidate", null, permit)
            assertEquals(1, pauses.activeCount)
        } finally {
            lease.close()
            read.join(5000)
        }
        assertEquals(0, pauses.activeCount)
    }

    @Test
    fun pauseAcquiredAndReleasedDuringConstructionStillRejectsCandidate() {
        val pauses = TnWakeOutputPauseLeases()
        val constructionStarted = CountDownLatch(1)
        val allowConstructionReturn = CountDownLatch(1)
        var candidate: String? = null
        val read = Thread {
            pauses.withProcessing {
                constructionStarted.countDown()
                check(allowConstructionReturn.await(5, TimeUnit.SECONDS))
                candidate = "utterance"
            }
        }
        read.start()
        assertTrue(constructionStarted.await(5, TimeUnit.SECONDS))
        val lease = pauses.acquire()
        lease.close()
        allowConstructionReturn.countDown()
        read.join(5000)
        try {
            assertEquals("utterance", candidate)
            assertEquals("A completed output pause overlapping construction must invalidate the candidate", null, pauses.tryAdmit())
        } finally {
            read.join(5000)
        }
    }

    @Test
    fun pauseWithoutCandidateDoesNotInvalidateTheNextCandidate() {
        val pauses = TnWakeOutputPauseLeases()
        val completed = pauses.withProcessing { pauses.acquire().close() }
        assertTrue(completed)
        pauses.clearCandidateBoundary()

        val permit = pauses.tryAdmit()
        try {
            assertTrue("A pause in a no-candidate frame must not reject the next candidate", permit != null)
        } finally {
            permit?.close()
        }
    }

    @Test
    fun pauseBetweenCandidateConstructionAndAdmissionRejectsEvenAfterClosing() {
        val pauses = TnWakeOutputPauseLeases()
        pauses.withProcessing { pauses.markCandidate() }
        val lease = pauses.acquire()
        lease.close()

        assertEquals("A pause before admission must invalidate the candidate", null, pauses.tryAdmit())
    }

    @Test
    fun processPauseSurvivesWorkerReplacementUntilOutputCloses() {
        val pauses = TnWakeOutputPauseLeases()
        val oldWorkerEntered = CountDownLatch(1)
        val allowOldWorkerExit = CountDownLatch(1)
        val replacementEntered = CountDownLatch(1)
        val replacementAttempted = AtomicBoolean(false)
        val allowReplacementExit = CountDownLatch(1)
        val oldWorker = Thread {
            pauses.withProcessing {
                oldWorkerEntered.countDown()
                check(allowOldWorkerExit.await(5, TimeUnit.SECONDS))
            }
        }
        oldWorker.start()
        assertTrue(oldWorkerEntered.await(5, TimeUnit.SECONDS))

        val output = pauses.acquire()
        try {
            allowOldWorkerExit.countDown()
            oldWorker.join(5000)
            assertFalse("A replacement worker must not enter while output is active", pauses.withProcessing {
                replacementAttempted.set(true)
                replacementEntered.countDown()
            })
            assertFalse(replacementAttempted.get())
        } finally {
            output.close()
        }
        val replacement = Thread {
            pauses.withProcessing {
                replacementEntered.countDown()
                check(allowReplacementExit.await(5, TimeUnit.SECONDS))
            }
        }
        replacement.start()
        assertTrue(replacementEntered.await(5, TimeUnit.SECONDS))
        allowReplacementExit.countDown()
        replacement.join(5000)
        assertEquals(0, pauses.activeCount)
    }

    @Test
    fun aSecondReturnedBlockCannotCrossCandidateAdmissionBoundary() {
        val pauses = TnWakeOutputPauseLeases()
        pauses.withProcessing { pauses.markCandidate() }

        assertFalse(
            "A later returned block must not clear the pending candidate admission",
            pauses.withProcessing { fail("A later block crossed the candidate admission boundary") },
        )
        val permit = pauses.tryAdmit()
        assertTrue(permit != null)
        permit!!.close()
    }

    @Test
    fun pauseAcquiredAfterAdmissionDoesNotInvalidateTheAdmittedTurn() {
        val pauses = TnWakeOutputPauseLeases()
        val permit = pauses.tryAdmit()
        assertTrue(permit != null)
        val lease = pauses.acquire()
        try {
            assertEquals(0, pauses.activeCount)
            assertFalse(pauses.withProcessing { fail("A second candidate cannot enter while the turn is admitted") })
        } finally {
            lease.close()
            permit!!.close()
        }
        assertEquals(0, pauses.activeCount)
    }

    @Test
    fun pauseBeforeAdmittedOperationStartBlocksTheCallback() {
        val pauses = TnWakeOutputPauseLeases()
        val permit = pauses.tryAdmit()!!
        val lease = pauses.acquire()
        try {
            val invoked = AtomicBoolean(false)
            val result = AtomicReference<Boolean?>(null)
            val worker = Thread {
                result.set(permit.runIfAdmittedResult {
                    invoked.set(true)
                    true
                })
            }
            worker.start()
            worker.join(5000)
            assertFalse("A pause ordered before operation start must reject the callback", invoked.get())
            assertNull(result.get())
            assertFalse("No new candidate may enter while pause is active", pauses.withProcessing { })
        } finally {
            lease.close()
            permit.close()
        }
    }

    @Test
    fun pauseAcquiredDuringAdmittedOperationDoesNotCancelIt() {
        val pauses = TnWakeOutputPauseLeases()
        val permit = pauses.tryAdmit()!!
        val operationStarted = CountDownLatch(1)
        val operationFinished = CountDownLatch(1)
        val operationDone = CountDownLatch(1)
        Thread {
            permit.runIfAdmittedResult {
                operationStarted.countDown()
                operationFinished.await(5, java.util.concurrent.TimeUnit.SECONDS)
                operationDone.countDown()
            }
        }.start()
        assertTrue(operationStarted.await(5, java.util.concurrent.TimeUnit.SECONDS))
        // A pause acquired after the linearization point becomes pending but must not
        // cancel the in-flight operation.
        val lease = pauses.acquire()
        try {
            assertFalse("No new candidate may enter while pause is active", pauses.withProcessing { })
            operationFinished.countDown()
            assertTrue(operationDone.await(5, java.util.concurrent.TimeUnit.SECONDS))
        } finally {
            lease.close()
            permit.close()
        }
    }

    @Test
    fun admittedResultIsPreservedThroughPermit() {
        val pauses = TnWakeOutputPauseLeases()
        val permit = pauses.tryAdmit()!!
        try {
            val admitted = permit.runIfAdmittedResult { "tn-wake-success" }
            assertEquals("tn-wake-success", admitted)
        } finally {
            permit.close()
        }
        // After close no further operation may start.
        val later = permit.runIfAdmittedResult { "should-not-run" }
        assertNull("A closed permit must reject subsequent operations", later)
    }
}
