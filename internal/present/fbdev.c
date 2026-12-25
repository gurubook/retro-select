#include <errno.h>
#include <fcntl.h>
#include <linux/fb.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <unistd.h>

#include "fbdev.h"

static void set_error(fbdev_screen *s, const char *msg)
{
    snprintf(s->error, sizeof(s->error), "%s", msg);
}

int fbdev_open(const char *path, fbdev_screen *out)
{
    struct fb_var_screeninfo v;
    struct fb_fix_screeninfo f;
    size_t len;
    void *mem;
    int fd;

    memset(out, 0, sizeof(*out));

    fd = open(path, O_RDWR);
    if (fd < 0) {
        snprintf(out->error, sizeof(out->error), "open %s: %s", path, strerror(errno));
        return -1;
    }

    if (ioctl(fd, FBIOGET_VSCREENINFO, &v) < 0) {
        snprintf(out->error, sizeof(out->error), "FBIOGET_VSCREENINFO: %s", strerror(errno));
        close(fd);
        return -1;
    }
    if (ioctl(fd, FBIOGET_FSCREENINFO, &f) < 0) {
        snprintf(out->error, sizeof(out->error), "FBIOGET_FSCREENINFO: %s", strerror(errno));
        close(fd);
        return -1;
    }

    if (v.bits_per_pixel != 16 && v.bits_per_pixel != 24 && v.bits_per_pixel != 32) {
        snprintf(out->error, sizeof(out->error),
                 "unsupported bits_per_pixel %u (want 16, 24 or 32)",
                 (unsigned)v.bits_per_pixel);
        close(fd);
        return -1;
    }

    out->xres = (int)v.xres;
    out->yres = (int)v.yres;
    out->bpp = (int)v.bits_per_pixel;
    out->line_length = (int)f.line_length;
    out->red_offset = (int)v.red.offset;
    out->red_length = (int)v.red.length;
    out->green_offset = (int)v.green.offset;
    out->green_length = (int)v.green.length;
    out->blue_offset = (int)v.blue.offset;
    out->blue_length = (int)v.blue.length;
    memcpy(out->id, f.id, sizeof(out->id));
    out->id[sizeof(out->id) - 1] = '\0';

    len = f.smem_len;
    if (len == 0)
        len = (size_t)f.line_length * v.yres_virtual;
    if (len == 0) {
        set_error(out, "framebuffer has no memory (smem_len=0)");
        close(fd);
        return -1;
    }

    mem = mmap(NULL, len, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    if (mem == MAP_FAILED) {
        snprintf(out->error, sizeof(out->error), "mmap: %s", strerror(errno));
        close(fd);
        return -1;
    }

    out->mem = (unsigned char *)mem;
    out->fd = fd;
    out->ok = 1;
    return 0;
}

void fbdev_close(fbdev_screen *s)
{
    if (!s->ok)
        return;
    if (s->mem != NULL)
        munmap(s->mem, (size_t)s->line_length * s->yres);
    if (s->fd >= 0)
        close(s->fd);
    s->ok = 0;
}

/* Scale an 8-bit channel value down to `length` bits with rounding. */
static unsigned scale8(unsigned v, int length)
{
    unsigned max;
    if (length >= 8)
        return v;
    if (length <= 0)
        return 0;
    max = (1u << length) - 1u;
    return (v * max + 127u) / 255u;
}

static unsigned long make_pixel(const fbdev_screen *s, unsigned r, unsigned g, unsigned b)
{
    unsigned long p = 0;
    if (s->red_length > 0)
        p |= (unsigned long)scale8(r, s->red_length) << s->red_offset;
    if (s->green_length > 0)
        p |= (unsigned long)scale8(g, s->green_length) << s->green_offset;
    if (s->blue_length > 0)
        p |= (unsigned long)scale8(b, s->blue_length) << s->blue_offset;
    return p;
}

void fbdev_present(fbdev_screen *s, const unsigned char *rgba, int w, int h)
{
    int x, y;

    if (!s->ok || s->mem == NULL)
        return;
    if (w > s->xres)
        w = s->xres;
    if (h > s->yres)
        h = s->yres;

    for (y = 0; y < h; y++) {
        unsigned char *row = s->mem + (size_t)y * s->line_length;
        const unsigned char *src = rgba + (size_t)y * w * 4;
        for (x = 0; x < w; x++) {
            unsigned long p = make_pixel(s, src[4 * x], src[4 * x + 1], src[4 * x + 2]);
            switch (s->bpp) {
            case 16: {
                uint16_t v = (uint16_t)p;
                memcpy(row + 2 * x, &v, 2);
                break;
            }
            case 24:
                row[3 * x + 0] = (unsigned char)(p & 0xff);
                row[3 * x + 1] = (unsigned char)((p >> 8) & 0xff);
                row[3 * x + 2] = (unsigned char)((p >> 16) & 0xff);
                break;
            case 32: {
                uint32_t v = (uint32_t)p;
                memcpy(row + 4 * x, &v, 4);
                break;
            }
            default:
                return; /* rejected at open; nothing sensible to do */
            }
        }
    }
}