/* retro_probe.h — C shim for probing libretro core metadata. */
#ifndef RETRO_PROBE_H
#define RETRO_PROBE_H

#define RETRO_PROBE_NAME_MAX 256
#define RETRO_PROBE_VERSION_MAX 128
#define RETRO_PROBE_EXTENSIONS_MAX 512
#define RETRO_PROBE_ERROR_MAX 256

typedef struct {
    int ok;
    unsigned api_version;
    char library_name[RETRO_PROBE_NAME_MAX];
    char library_version[RETRO_PROBE_VERSION_MAX];
    char valid_extensions[RETRO_PROBE_EXTENSIONS_MAX];
    char error[RETRO_PROBE_ERROR_MAX];
} retro_probe_result;

/* Probe a libretro core shared object for metadata.
 *
 * Only the metadata entry points (retro_api_version, retro_get_system_info)
 * are called; retro_init is never invoked. The dlopen handle is intentionally
 * leaked: dlclose on a libretro core can crash the process. */
void retro_probe(const char *path, retro_probe_result *out);

#endif /* RETRO_PROBE_H */