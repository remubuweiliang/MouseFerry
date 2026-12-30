#pragma once
char *mf_languages(void);
void mf_screen(int *width, int *height);
void mf_cursor(int hide, int x, int y);
void mf_error(const char *message);
void mf_run(const char *html);
