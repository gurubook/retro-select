#include <dlfcn.h>
#include <string.h>

#include "../../third_party/libretro.h"
#include "retro_probe.h"

typedef unsigned (*fn_retro_api_version)(void);
typedef void (*fn_retro_get_system_info)(struct retro_system_info *);

static void copy_str(char *dst, size_t dstsz, const char *src)
{
    if (src == NULL) {
        dst[0] = '\0';
        return;
    }
    strncpy(dst, src, dstsz - 1);
    dst[dstsz - 1] = '\0';
}

void retro_probe(const char *path, retro_probe_result *out)
{
    void *handle;
    fn_retro_api_version api_version;
    fn_retro_get_system_info get_info;
    struct retro_system_info *info;
    /* Oversized, zeroed buffer: a core built against a newer libretro.h with
     * extra trailing fields in retro_system_info can write past our struct
     * definition without corrupting the stack. */
    union {
        char buf[512];
        struct retro_system_info info;
    } u;

    memset(out, 0, sizeof(*out));

    /* RTLD_LOCAL keeps each core's symbols to itself. The handle is never
     * closed on purpose (see header comment). */
    handle = dlopen(path, RTLD_LAZY | RTLD_LOCAL);
    if (handle == NULL) {
        const char *e = dlerror();
        copy_str(out->error, sizeof(out->error), e != NULL ? e : "dlopen failed");
        return;
    }

    api_version = (fn_retro_api_version)dlsym(handle, "retro_api_version");
    if (api_version == NULL) {
        copy_str(out->error, sizeof(out->error),
                 "not a libretro core: missing symbol retro_api_version");
        return;
    }
    out->api_version = api_version();

    get_info = (fn_retro_get_system_info)dlsym(handle, "retro_get_system_info");
    if (get_info == NULL) {
        copy_str(out->error, sizeof(out->error),
                 "not a libretro core: missing symbol retro_get_system_info");
        return;
    }

    memset(&u, 0, sizeof(u));
    info = &u.info;
    get_info(info);

    copy_str(out->library_name, sizeof(out->library_name), info->library_name);
    copy_str(out->library_version, sizeof(out->library_version), info->library_version);
    copy_str(out->valid_extensions, sizeof(out->valid_extensions), info->valid_extensions);
    out->ok = 1;
}