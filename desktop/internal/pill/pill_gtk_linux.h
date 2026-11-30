#ifndef COPPERLIT_PILL_GTK_LINUX_H
#define COPPERLIT_PILL_GTK_LINUX_H

int pill_init_window(void);
void pill_apply_state(
    const char *clock_text,
    int running,
    int paused,
    int overtime,
    int mode_down,
    double progress,
    int pulse,
    int light,
    int pos_mode,
    int width,
    int height
);
void pill_schedule_idle(void);
void pill_run_main(void);

#endif
