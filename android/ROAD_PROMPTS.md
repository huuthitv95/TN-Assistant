# TN Speed Warning Audio Prompts

The files `tn_road_overspeed_south.mp3` and `tn_road_overspeed_north.mp3` are currently generated from TN-authored text: “Pay attention to your speed. You have reached the warning threshold.” This wording is suitable for the -5/0/+5 km/h thresholds; it does not claim that the driver has exceeded the legal limit when a lower warning threshold is selected.

- Southern Vietnam default: female **Thuy Dung** preset.
- Northern Vietnam when `agent_voice=north` is selected: female **Ngoc Huyen** preset.
- These are the current TN-generated assets, not a restriction on original-app materials. The owner-authorized original app may be used as a source for audio, voice prompts, artwork, and other resources when that is appropriate to restore original behavior or achieve parity.
- Do not clone a user's personal voice without the required authorization. Preserve any applicable third-party rights and licenses.
- Play from APK resources. Do not send GPS coordinates or prompt text to TTS at warning time, and do not consume provider quota for a warning.
- These prompts are TN-authored. Exact wording or acoustic parity with the original app has not yet been established.

Model and preset source: [VieNeu-TTS-v3-Turbo](https://huggingface.co/pnnbao-ump/VieNeu-TTS-v3-Turbo), Apache-2.0; SDK: [VieNeu-TTS](https://github.com/pnnbao97/VieNeu-TTS). The model is not packaged in the APK. Model version, SDK version, preset, duration, and SHA-256 for each audio file are recorded in `road-prompts.json`.

Rebuild with Python 3.12, `vieneu==3.8.3`, `huggingface-hub==1.33.0`, `onnxruntime==1.30.0`, and FFmpeg on PATH:

```text
python deploy/prepare_speech.py --kind tts --root <model-directory-outside-repo>
python scripts/generate_road_prompts.py --model-root <model-directory-outside-repo>
```

The preparation step downloads the public model. Prompt generation runs offline, validates the pinned model, preset, and waveform, normalizes the peak to 0.85, and encodes mono MP3 at 96 kbps. Inference is stochastic, so regeneration may produce different checksums; listen to and re-accept the audio before release. The player cancels prompts that have not prepared within two seconds, does not queue prompts, stops when data becomes stale or the mode/voice/session changes, and releases audio focus.

Automated content inspection of the two current MP3 files with Whisper-small (MP3 decoded to mono 16 kHz float32 PCM through FFmpeg) did not match the text exactly: the Southern sample was transcribed with “ma” instead of “you,” and the Northern sample with a phrase resembling “warning sign” instead of “warning.” This may be an ASR or pronunciation issue; listening acceptance is still required to distinguish them. MediaPlayer/lifecycle tests prove only playback and stop behavior, not voice quality or acoustic parity.
