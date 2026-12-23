/* Microphone capture shim over miniaudio (PulseAudio / PipeWire-pulse / ALSA).
 *
 * Blood never sees a callback: the miniaudio data callback appends float
 * samples to a mutex-protected ring buffer and Blood polls it non-blockingly,
 * mirroring the original Go worker's buffered channel plus Drain method.
 */
#define MA_NO_ENCODING
#define MA_NO_DECODING
#define MA_NO_GENERATION
#define MINIAUDIO_IMPLEMENTATION
#include "miniaudio.h"

#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define OV_RING_CAP 32768u
#define OV_NAME_CAP 512u

static void set_err(char *err, size_t cap, const char *msg) {
  if (err == NULL || cap == 0) return;
  if (msg == NULL) msg = "";
  size_t n = strlen(msg);
  if (n >= cap) n = cap - 1;
  memcpy(err, msg, n);
  err[n] = '\0';
}

static int ascii_lower(int c) {
  if (c >= 'A' && c <= 'Z') return c + ('a' - 'A');
  return c;
}

static int contains_ci(const char *haystack, const char *needle) {
  if (haystack == NULL || needle == NULL) return 0;
  size_t nl = strlen(needle);
  if (nl == 0) return 1;
  size_t hl = strlen(haystack);
  if (nl > hl) return 0;
  for (size_t i = 0; i + nl <= hl; i++) {
    size_t j = 0;
    while (j < nl && ascii_lower((unsigned char)haystack[i + j]) ==
                         ascii_lower((unsigned char)needle[j])) {
      j++;
    }
    if (j == nl) return 1;
  }
  return 0;
}

static const char *result_text(ma_result result) {
  return ma_result_description(result);
}

typedef struct ov_audio_probe {
  ma_context context;
  ma_device_info *playback;
  ma_device_info *capture;
  ma_uint32 playback_count;
  ma_uint32 capture_count;
  int inited;
} ov_audio_probe;

void *ov_audio_probe_new(char *mut_err, size_t err_cap) {
  ov_audio_probe *probe = (ov_audio_probe *)calloc(1, sizeof(ov_audio_probe));
  if (probe == NULL) {
    set_err(mut_err, err_cap, "could not initialize audio: out of memory");
    return NULL;
  }
  ma_result result = ma_context_init(NULL, 0, NULL, &probe->context);
  if (result != MA_SUCCESS) {
    char msg[256];
    snprintf(msg, sizeof(msg), "could not initialize audio: %s",
             result_text(result));
    set_err(mut_err, err_cap, msg);
    free(probe);
    return NULL;
  }
  probe->inited = 1;
  result = ma_context_get_devices(&probe->context, &probe->playback,
                                  &probe->playback_count, &probe->capture,
                                  &probe->capture_count);
  if (result != MA_SUCCESS) {
    char msg[256];
    snprintf(msg, sizeof(msg), "could not enumerate audio devices: %s",
             result_text(result));
    set_err(mut_err, err_cap, msg);
    ma_context_uninit(&probe->context);
    free(probe);
    return NULL;
  }
  return probe;
}

int32_t ov_audio_probe_count(void *handle) {
  ov_audio_probe *probe = (ov_audio_probe *)handle;
  if (probe == NULL) return 0;
  return (int32_t)probe->capture_count;
}

int32_t ov_audio_probe_name(void *handle, int32_t index, char *out,
                            size_t out_cap) {
  ov_audio_probe *probe = (ov_audio_probe *)handle;
  if (probe == NULL || index < 0 || (ma_uint32)index >= probe->capture_count) {
    if (out != NULL && out_cap > 0) out[0] = '\0';
    return 0;
  }
  const char *name = probe->capture[index].name;
  size_t n = strlen(name);
  if (out != NULL && out_cap > 0) {
    if (n >= out_cap) n = out_cap - 1;
    memcpy(out, name, n);
    out[n] = '\0';
  }
  return (int32_t)n;
}

void ov_audio_probe_free(void *handle) {
  ov_audio_probe *probe = (ov_audio_probe *)handle;
  if (probe == NULL) return;
  if (probe->inited) {
    ma_context_uninit(&probe->context);
  }
  free(probe);
}

typedef struct ov_audio_capture {
  ma_context context;
  ma_device device;
  int context_inited;
  int device_inited;
  int started;
  int has_device_id;
  ma_device_id device_id;
  char name[OV_NAME_CAP];
  uint32_t sample_rate;
  float ring[OV_RING_CAP];
  ma_uint32 read_pos;
  ma_uint32 write_pos;
  ma_uint32 count;
  pthread_mutex_t lock;
  int lock_inited;
} ov_audio_capture;

static void audio_callback(ma_device *device, void *output, const void *input,
                           ma_uint32 frame_count) {
  (void)output;
  ov_audio_capture *cap = (ov_audio_capture *)device->pUserData;
  if (cap == NULL || input == NULL || frame_count == 0) return;
  const float *samples = (const float *)input;
  pthread_mutex_lock(&cap->lock);
  for (ma_uint32 i = 0; i < frame_count; i++) {
    if (cap->count >= OV_RING_CAP) break;
    cap->ring[cap->write_pos] = samples[i];
    cap->write_pos = (cap->write_pos + 1u) % OV_RING_CAP;
    cap->count++;
  }
  pthread_mutex_unlock(&cap->lock);
}

static void destroy_capture(ov_audio_capture *cap) {
  if (cap == NULL) return;
  if (cap->device_inited) {
    ma_device_uninit(&cap->device);
    cap->device_inited = 0;
  }
  if (cap->context_inited) {
    ma_context_uninit(&cap->context);
    cap->context_inited = 0;
  }
  if (cap->lock_inited) {
    pthread_mutex_destroy(&cap->lock);
    cap->lock_inited = 0;
  }
  free(cap);
}

void *ov_audio_capture_open(const char *query, uint32_t sample_rate,
                            char *out_name, size_t out_name_cap,
                            int32_t *out_matches, char *err, size_t err_cap) {
  if (out_name != NULL && out_name_cap > 0) out_name[0] = '\0';
  if (out_matches != NULL) *out_matches = 0;
  if (err != NULL && err_cap > 0) err[0] = '\0';

  ov_audio_capture *cap = (ov_audio_capture *)calloc(1, sizeof(ov_audio_capture));
  if (cap == NULL) {
    set_err(err, err_cap, "could not initialize audio: out of memory");
    return NULL;
  }
  if (pthread_mutex_init(&cap->lock, NULL) != 0) {
    set_err(err, err_cap, "could not initialize audio: mutex init failed");
    free(cap);
    return NULL;
  }
  cap->lock_inited = 1;
  cap->sample_rate = sample_rate;

  ma_result result = ma_context_init(NULL, 0, NULL, &cap->context);
  if (result != MA_SUCCESS) {
    char msg[256];
    snprintf(msg, sizeof(msg), "could not initialize audio: %s",
             result_text(result));
    set_err(err, err_cap, msg);
    destroy_capture(cap);
    return NULL;
  }
  cap->context_inited = 1;

  ma_device_info *playback = NULL;
  ma_device_info *capture = NULL;
  ma_uint32 playback_count = 0;
  ma_uint32 capture_count = 0;
  result = ma_context_get_devices(&cap->context, &playback, &playback_count,
                                  &capture, &capture_count);
  if (result != MA_SUCCESS) {
    char msg[256];
    snprintf(msg, sizeof(msg), "could not enumerate audio devices: %s",
             result_text(result));
    set_err(err, err_cap, msg);
    destroy_capture(cap);
    return NULL;
  }

  int32_t matches = 0;
  const char *chosen_name = NULL;
  int chosen_has_id = 0;
  ma_device_id chosen_id;
  memset(&chosen_id, 0, sizeof(chosen_id));

  if (query != NULL) {
    for (ma_uint32 i = 0; i < capture_count; i++) {
      if (!contains_ci(capture[i].name, query)) continue;
      matches++;
      if (matches == 1) {
        chosen_name = capture[i].name;
        memcpy(&chosen_id, &capture[i].id, sizeof(chosen_id));
        chosen_has_id = 1;
      }
    }
    if (matches == 0) {
      char msg[512];
      snprintf(msg, sizeof(msg),
               "no input device matches \"%.200s\"; use --list-devices to see "
               "the available names",
               query);
      set_err(err, err_cap, msg);
      destroy_capture(cap);
      return NULL;
    }
  } else {
    for (ma_uint32 i = 0; i < capture_count; i++) {
      if (capture[i].isDefault != 0) {
        chosen_name = capture[i].name;
        break;
      }
    }
  }

  if (chosen_name != NULL) {
    snprintf(cap->name, sizeof(cap->name), "%s", chosen_name);
  } else {
    snprintf(cap->name, sizeof(cap->name), "default input");
  }
  if (chosen_has_id) {
    cap->has_device_id = 1;
    memcpy(&cap->device_id, &chosen_id, sizeof(chosen_id));
  }
  if (out_matches != NULL) *out_matches = matches;
  if (out_name != NULL && out_name_cap > 0) {
    snprintf(out_name, out_name_cap, "%s", cap->name);
  }

  ma_device_config config = ma_device_config_init(ma_device_type_capture);
  config.capture.format = ma_format_f32;
  config.capture.channels = 1;
  config.sampleRate = sample_rate;
  if (cap->has_device_id) {
    config.capture.pDeviceID = &cap->device_id;
  }
  config.dataCallback = audio_callback;
  config.pUserData = cap;

  result = ma_device_init(&cap->context, &config, &cap->device);
  if (result != MA_SUCCESS) {
    char msg[256];
    snprintf(msg, sizeof(msg), "could not open audio input: %s",
             result_text(result));
    set_err(err, err_cap, msg);
    destroy_capture(cap);
    return NULL;
  }
  cap->device_inited = 1;

  result = ma_device_start(&cap->device);
  if (result != MA_SUCCESS) {
    char msg[256];
    snprintf(msg, sizeof(msg), "could not start audio input: %s",
             result_text(result));
    set_err(err, err_cap, msg);
    destroy_capture(cap);
    return NULL;
  }
  cap->started = 1;
  return cap;
}

int32_t ov_audio_capture_read(void *handle, float *out, size_t max) {
  ov_audio_capture *cap = (ov_audio_capture *)handle;
  if (cap == NULL || out == NULL || max == 0) return 0;
  pthread_mutex_lock(&cap->lock);
  ma_uint32 n = cap->count < max ? cap->count : (ma_uint32)max;
  for (ma_uint32 i = 0; i < n; i++) {
    out[i] = cap->ring[cap->read_pos];
    cap->read_pos = (cap->read_pos + 1u) % OV_RING_CAP;
  }
  cap->count -= n;
  pthread_mutex_unlock(&cap->lock);
  return (int32_t)n;
}

void ov_audio_capture_drain(void *handle) {
  ov_audio_capture *cap = (ov_audio_capture *)handle;
  if (cap == NULL) return;
  pthread_mutex_lock(&cap->lock);
  cap->read_pos = 0;
  cap->write_pos = 0;
  cap->count = 0;
  pthread_mutex_unlock(&cap->lock);
}

uint32_t ov_audio_capture_sample_rate(void *handle) {
  ov_audio_capture *cap = (ov_audio_capture *)handle;
  return cap == NULL ? 0u : cap->sample_rate;
}

void ov_audio_capture_close(void *handle) {
  ov_audio_capture *cap = (ov_audio_capture *)handle;
  if (cap == NULL) return;
  if (cap->started) {
    ma_device_stop(&cap->device);
    cap->started = 0;
  }
  destroy_capture(cap);
}
