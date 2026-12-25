/* fbdev.h — minimal Linux framebuffer presentation shim. */
#ifndef FBDEV_SHIM_H
#define FBDEV_SHIM_H

typedef struct {
    int ok;
    int fd;
    unsigned char *mem;    /* mmap'd framebuffer memory */
    int xres, yres;        /* visible resolution */
    int bpp;               /* bits per pixel (16, 24 or 32) */
    int line_length;       /* bytes per row in fb memory */
    int red_offset, red_length;
    int green_offset, green_length;
    int blue_offset, blue_length;
    char id[17];
    char error[160];
} fbdev_screen;

/* Open a framebuffer device: probe geometry via ioctl, mmap the memory.
 * Returns 0 on success, -1 with out->error set on failure. */
int fbdev_open(const char *path, fbdev_screen *out);

/* Unmap and close. */
void fbdev_close(fbdev_screen *s);

/* Convert an RGBA8888 canvas (w*h pixels, 4 bytes each in R,G,B,A order)
 * to the device pixel format and copy it into fb memory. Areas outside
 * the visible resolution are clipped. */
void fbdev_present(fbdev_screen *s, const unsigned char *rgba, int w, int h);

#endif /* FBDEV_SHIM_H */