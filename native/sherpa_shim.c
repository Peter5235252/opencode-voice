/* Minimal C ABI shim around the sherpa-onnx C API.
 *
 * Blood owns the keyword lists and all command/state logic; this shim only
 * hides the large, version-dependent SherpaOnnxKeywordSpotterConfig struct
 * layout and the stream/result pointer lifetime rules.
 */
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#include "c-api.h"

typedef struct ov_detector {
  const SherpaOnnxKeywordSpotter *spotter;
  const SherpaOnnxOnlineStream *wake;
  const SherpaOnnxOnlineStream *command;
  const SherpaOnnxOnlineStream *mini;
  const SherpaOnnxOnlineStream *pending;
} ov_detector;

typedef struct ov_wave {
  const SherpaOnnxWave *wave;
  int32_t rate;
  int32_t count;
} ov_wave;

static void copy_out(char *out, size_t cap, const char *text) {
  if (out == NULL || cap == 0) return;
  if (text == NULL) text = "";
  size_t n = strlen(text);
  if (n >= cap) n = cap - 1;
  memcpy(out, text, n);
  out[n] = '\0';
}

void *ov_detector_create(const char *encoder, const char *decoder,
                         const char *joiner, const char *tokens,
                         const char *wake_keywords,
                         const char *command_keywords,
                         const char *mini_keywords,
                         const char *pending_keywords, float threshold) {
  if (encoder == NULL || decoder == NULL || joiner == NULL || tokens == NULL) {
    return NULL;
  }

  SherpaOnnxKeywordSpotterConfig config;
  memset(&config, 0, sizeof(config));
  config.feat_config.sample_rate = 16000;
  config.feat_config.feature_dim = 80;
  config.model_config.transducer.encoder = encoder;
  config.model_config.transducer.decoder = decoder;
  config.model_config.transducer.joiner = joiner;
  config.model_config.tokens = tokens;
  config.model_config.model_type = "zipformer2";
  config.model_config.num_threads = 1;
  config.model_config.provider = "cpu";
  config.keywords_buf = wake_keywords;
  config.keywords_buf_size =
      wake_keywords == NULL ? 0 : (int32_t)strlen(wake_keywords);
  config.keywords_score = 1.0f;
  config.keywords_threshold = threshold;

  const SherpaOnnxKeywordSpotter *spotter =
      SherpaOnnxCreateKeywordSpotter(&config);
  if (spotter == NULL) return NULL;

  ov_detector *det = (ov_detector *)calloc(1, sizeof(ov_detector));
  if (det == NULL) {
    SherpaOnnxDestroyKeywordSpotter(spotter);
    return NULL;
  }
  det->spotter = spotter;
  det->wake = SherpaOnnxCreateKeywordStream(spotter);
  det->command =
      SherpaOnnxCreateKeywordStreamWithKeywords(spotter, command_keywords);
  det->mini = SherpaOnnxCreateKeywordStreamWithKeywords(spotter, mini_keywords);
  det->pending =
      SherpaOnnxCreateKeywordStreamWithKeywords(spotter, pending_keywords);

  if (det->wake == NULL || det->command == NULL || det->mini == NULL ||
      det->pending == NULL) {
    if (det->pending != NULL) SherpaOnnxDestroyOnlineStream(det->pending);
    if (det->mini != NULL) SherpaOnnxDestroyOnlineStream(det->mini);
    if (det->command != NULL) SherpaOnnxDestroyOnlineStream(det->command);
    if (det->wake != NULL) SherpaOnnxDestroyOnlineStream(det->wake);
    SherpaOnnxDestroyKeywordSpotter(spotter);
    free(det);
    return NULL;
  }
  return det;
}

static int32_t accept_stream(const SherpaOnnxKeywordSpotter *spotter,
                             const SherpaOnnxOnlineStream *stream,
                             int32_t sample_rate, const float *samples,
                             size_t count, char *out, size_t out_cap) {
  if (spotter == NULL || stream == NULL || samples == NULL || count == 0) {
    return 0;
  }
  SherpaOnnxOnlineStreamAcceptWaveform(stream, sample_rate, samples,
                                       (int32_t)count);
  while (SherpaOnnxIsKeywordStreamReady(spotter, stream)) {
    SherpaOnnxDecodeKeywordStream(spotter, stream);
    const SherpaOnnxKeywordResult *result =
        SherpaOnnxGetKeywordResult(spotter, stream);
    if (result != NULL && result->keyword != NULL && result->keyword[0] != '\0') {
      copy_out(out, out_cap, result->keyword);
      SherpaOnnxDestroyKeywordResult(result);
      SherpaOnnxResetKeywordStream(spotter, stream);
      return 1;
    }
    if (result != NULL) SherpaOnnxDestroyKeywordResult(result);
  }
  copy_out(out, out_cap, "");
  return 0;
}

int32_t ov_detector_accept_wake(void *handle, int32_t sample_rate,
                                const float *samples, size_t count, char *out,
                                size_t out_cap) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL) return 0;
  return accept_stream(det->spotter, det->wake, sample_rate, samples, count,
                       out, out_cap);
}

int32_t ov_detector_accept_command(void *handle, int32_t sample_rate,
                                   const float *samples, size_t count,
                                   char *out, size_t out_cap) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL) return 0;
  return accept_stream(det->spotter, det->command, sample_rate, samples, count,
                       out, out_cap);
}

int32_t ov_detector_accept_mini(void *handle, int32_t sample_rate,
                                const float *samples, size_t count, char *out,
                                size_t out_cap) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL) return 0;
  return accept_stream(det->spotter, det->mini, sample_rate, samples, count,
                       out, out_cap);
}

int32_t ov_detector_accept_pending(void *handle, int32_t sample_rate,
                                   const float *samples, size_t count,
                                   char *out, size_t out_cap) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL) return 0;
  return accept_stream(det->spotter, det->pending, sample_rate, samples, count,
                       out, out_cap);
}

void ov_detector_reset_wake(void *handle) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL || det->spotter == NULL || det->wake == NULL) return;
  SherpaOnnxResetKeywordStream(det->spotter, det->wake);
}

void ov_detector_reset_command(void *handle) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL || det->spotter == NULL || det->command == NULL) return;
  SherpaOnnxResetKeywordStream(det->spotter, det->command);
}

void ov_detector_reset_mini(void *handle) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL || det->spotter == NULL || det->mini == NULL) return;
  SherpaOnnxResetKeywordStream(det->spotter, det->mini);
}

void ov_detector_reset_pending(void *handle) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL || det->spotter == NULL || det->pending == NULL) return;
  SherpaOnnxResetKeywordStream(det->spotter, det->pending);
}

void ov_detector_reset_all(void *handle) {
  ov_detector_reset_wake(handle);
  ov_detector_reset_command(handle);
  ov_detector_reset_mini(handle);
  ov_detector_reset_pending(handle);
}

void ov_detector_free(void *handle) {
  ov_detector *det = (ov_detector *)handle;
  if (det == NULL) return;
  if (det->pending != NULL) SherpaOnnxDestroyOnlineStream(det->pending);
  if (det->mini != NULL) SherpaOnnxDestroyOnlineStream(det->mini);
  if (det->command != NULL) SherpaOnnxDestroyOnlineStream(det->command);
  if (det->wake != NULL) SherpaOnnxDestroyOnlineStream(det->wake);
  if (det->spotter != NULL) SherpaOnnxDestroyKeywordSpotter(det->spotter);
  free(det);
}

void *ov_wave_read(const char *path) {
  if (path == NULL) return NULL;
  const SherpaOnnxWave *wave = SherpaOnnxReadWave(path);
  if (wave == NULL) return NULL;
  ov_wave *out = (ov_wave *)calloc(1, sizeof(ov_wave));
  if (out == NULL) {
    SherpaOnnxFreeWave(wave);
    return NULL;
  }
  out->wave = wave;
  out->rate = wave->sample_rate;
  out->count = wave->num_samples;
  return out;
}

int32_t ov_wave_rate(void *handle) {
  ov_wave *wave = (ov_wave *)handle;
  return wave == NULL ? 0 : wave->rate;
}

int32_t ov_wave_len(void *handle) {
  ov_wave *wave = (ov_wave *)handle;
  return wave == NULL ? 0 : wave->count;
}

int32_t ov_wave_copy(void *handle, int32_t offset, float *out, size_t max) {
  ov_wave *wave = (ov_wave *)handle;
  if (wave == NULL || wave->wave == NULL || out == NULL || max == 0) return 0;
  if (offset < 0 || offset >= wave->count) return 0;
  int32_t available = wave->count - offset;
  int32_t n = available < (int32_t)max ? available : (int32_t)max;
  if (n <= 0) return 0;
  memcpy(out, wave->wave->samples + offset, (size_t)n * sizeof(float));
  return n;
}

void ov_wave_free(void *handle) {
  ov_wave *wave = (ov_wave *)handle;
  if (wave == NULL) return;
  if (wave->wave != NULL) SherpaOnnxFreeWave(wave->wave);
  free(wave);
}
