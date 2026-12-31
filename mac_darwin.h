#pragma once
char *mf_languages(void);
void mf_screen(int *width, int *height);
void mf_cursor(int hide, int x, int y);
void mf_sync_cursor(int hide);
void mf_error(const char *message);
void mf_run(const char *html);

typedef struct {
    int x, y, w, h, mmw, mmh;
    unsigned int vendor, model, serial, unit;
} MFDisplay;
int mf_displays(MFDisplay *out, int capacity);
double mf_double_click(void);
int mf_post_key(int code, int down, int mods, int repeat);
int mf_post(int kind, int button, int x, int y, int clicks, int vertical, int horizontal, int mods);
