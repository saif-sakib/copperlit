#include "pill_gtk_linux.h"

#include <gtk/gtk.h>
#include <gdk/gdk.h>
#include <cairo.h>
#include <pango/pangocairo.h>
#include <math.h>
#include <string.h>

#ifndef M_PI
#define M_PI 3.14159265358979323846
#endif

extern int goPillIdleTick(void);

typedef struct {
    GtkWidget *win;
    char clock_text[64];
    int running;
    int paused;
    int overtime;
    int mode_down;
    double progress;
    int pulse;
    int light;
    int pos_mode;
    int width;
    int height;
    int shown;
    int positioned;
} PillStateC;

static PillStateC g_pill;
static volatile gint g_idle_pending = 0;

static void apply_click_through(GtkWidget *win) {
    if (!win) {
        return;
    }
    cairo_region_t *empty = cairo_region_create();
    gtk_widget_input_shape_combine_region(win, empty);
    GdkWindow *gw = gtk_widget_get_window(win);
    if (gw != NULL) {
        gdk_window_input_shape_combine_region(gw, empty, 0, 0);
        gdk_window_set_pass_through(gw, TRUE);
    }
    cairo_region_destroy(empty);
}

static void position_pill(void) {
    if (!g_pill.win || g_pill.width <= 0 || g_pill.height <= 0) {
        return;
    }
    GdkDisplay *display = gtk_widget_get_display(g_pill.win);
    if (!display) {
        display = gdk_display_get_default();
    }
    if (!display) {
        return;
    }
    GdkMonitor *mon = gdk_display_get_primary_monitor(display);
    if (!mon) {
        mon = gdk_display_get_monitor(display, 0);
    }
    if (!mon) {
        return;
    }
    GdkRectangle wa = {0, 0, 1280, 720};
    gdk_monitor_get_workarea(mon, &wa);

    const int margin_top = 8;
    const int margin_side = 12;
    int x = wa.x + (wa.width - g_pill.width) / 2;
    if (g_pill.pos_mode == 1) {
        x = wa.x + margin_side;
    } else if (g_pill.pos_mode == 2) {
        x = wa.x + wa.width - g_pill.width - margin_side;
    }
    int y = wa.y + margin_top;
    gtk_window_move(GTK_WINDOW(g_pill.win), x, y);
    g_pill.positioned = 1;
}

static void rounded_pill_path(cairo_t *cr, double x, double y, double w, double h) {
    double r = h * 0.5;
    if (r * 2.0 > w) {
        r = w * 0.5;
    }
    cairo_new_sub_path(cr);
    cairo_arc(cr, x + w - r, y + r, r, -M_PI * 0.5, M_PI * 0.5);
    cairo_arc(cr, x + r, y + r, r, M_PI * 0.5, M_PI * 1.5);
    cairo_close_path(cr);
}

static gboolean on_draw(GtkWidget *widget, cairo_t *cr, gpointer user_data) {
    (void)user_data;
    double w = (double)gtk_widget_get_allocated_width(widget);
    double h = (double)gtk_widget_get_allocated_height(widget);
    if (w <= 2.0 || h <= 2.0) {
        return FALSE;
    }

    GdkScreen *screen = gtk_widget_get_screen(widget);
    gboolean composited = screen != NULL && gdk_screen_is_composited(screen);
    if (composited) {
        cairo_save(cr);
        cairo_set_operator(cr, CAIRO_OPERATOR_SOURCE);
        cairo_set_source_rgba(cr, 0.0, 0.0, 0.0, 0.0);
        cairo_paint(cr);
        cairo_restore(cr);
    }
    cairo_set_operator(cr, CAIRO_OPERATOR_OVER);

    double accent_r = 0.58, accent_g = 0.64, accent_b = 0.72, accent_a = 0.75;
    if (g_pill.overtime) {
        if (g_pill.pulse) {
            accent_r = 1.00; accent_g = 0.42; accent_b = 0.42; accent_a = 0.88;
        } else {
            accent_r = 0.97; accent_g = 0.31; accent_b = 0.35; accent_a = 0.88;
        }
    } else if (g_pill.running) {
        accent_r = 0.13; accent_g = 0.77; accent_b = 0.37; accent_a = 0.88;
    } else if (g_pill.paused) {
        accent_r = 0.96; accent_g = 0.62; accent_b = 0.04; accent_a = 0.88;
    }

    double top_r, top_g, top_b, top_a;
    double bot_r, bot_g, bot_b, bot_a;
    if (g_pill.light) {
        if (g_pill.overtime) {
            top_r = 0.99; top_g = 0.90; top_b = 0.91; top_a = composited ? 0.56 : 1.0;
            bot_r = 0.96; bot_g = 0.82; bot_b = 0.84; bot_a = composited ? 0.50 : 1.0;
        } else if (g_pill.running || g_pill.paused) {
            top_r = 0.97; top_g = 0.98; top_b = 1.00; top_a = composited ? 0.48 : 1.0;
            bot_r = 0.90; bot_g = 0.93; bot_b = 0.97; bot_a = composited ? 0.42 : 1.0;
        } else {
            top_r = 0.95; top_g = 0.96; top_b = 0.98; top_a = composited ? 0.36 : 1.0;
            bot_r = 0.89; bot_g = 0.91; bot_b = 0.95; bot_a = composited ? 0.30 : 1.0;
        }
    } else {
        if (g_pill.overtime) {
            top_r = 0.24; top_g = 0.08; top_b = 0.11; top_a = composited ? 0.50 : 1.0;
            bot_r = 0.14; bot_g = 0.05; bot_b = 0.07; bot_a = composited ? 0.44 : 1.0;
        } else if (g_pill.running || g_pill.paused) {
            top_r = 0.09; top_g = 0.13; top_b = 0.21; top_a = composited ? 0.42 : 1.0;
            bot_r = 0.05; bot_g = 0.07; bot_b = 0.13; bot_a = composited ? 0.36 : 1.0;
        } else {
            top_r = 0.09; top_g = 0.13; top_b = 0.20; top_a = composited ? 0.30 : 1.0;
            bot_r = 0.05; bot_g = 0.07; bot_b = 0.12; bot_a = composited ? 0.24 : 1.0;
        }
    }

    if (!composited) {
        cairo_set_source_rgb(cr, bot_r, bot_g, bot_b);
        cairo_paint(cr);
    }

    rounded_pill_path(cr, 0.5, 0.5, w - 1.0, h - 1.0);
    cairo_save(cr);
    cairo_clip_preserve(cr);

    // Glass capsule fill
    cairo_pattern_t *bg = cairo_pattern_create_linear(0.0, 0.0, 0.0, h);
    cairo_pattern_add_color_stop_rgba(bg, 0.0, top_r, top_g, top_b, top_a);
    cairo_pattern_add_color_stop_rgba(bg, 1.0, bot_r, bot_g, bot_b, bot_a);
    cairo_set_source(cr, bg);
    cairo_fill_preserve(cr);
    cairo_pattern_destroy(bg);

    // Top specular sheen
    cairo_pattern_t *sheen = cairo_pattern_create_linear(0.0, 0.0, 0.0, h * 0.52);
    double sheen_peak = g_pill.light ? 0.16 : 0.11;
    cairo_pattern_add_color_stop_rgba(sheen, 0.0, 1.0, 1.0, 1.0, sheen_peak);
    cairo_pattern_add_color_stop_rgba(sheen, 1.0, 1.0, 1.0, 1.0, 0.0);
    cairo_set_source(cr, sheen);
    cairo_rectangle(cr, 0.0, 0.0, w, h * 0.52);
    cairo_fill(cr);
    cairo_pattern_destroy(sheen);

    // Bottom countdown / overtime progress bar clipped inside capsule
    if ((g_pill.mode_down && g_pill.progress > 0.0) || g_pill.overtime) {
        double frac = g_pill.overtime ? 1.0 : g_pill.progress;
        if (frac < 0.0) frac = 0.0;
        if (frac > 1.0) frac = 1.0;
        cairo_set_source_rgba(cr, accent_r, accent_g, accent_b, 0.12);
        cairo_rectangle(cr, 0.0, h - 2.5, w, 2.5);
        cairo_fill(cr);

        cairo_set_source_rgba(cr, accent_r, accent_g, accent_b, 0.78);
        cairo_rectangle(cr, 0.0, h - 2.3, w * frac, 2.3);
        cairo_fill(cr);
    }

    cairo_restore(cr);

    // Measure text and horizontally center [dot + gap + clock] inside pill
    PangoLayout *layout = pango_cairo_create_layout(cr);
    pango_layout_set_text(layout, g_pill.clock_text[0] ? g_pill.clock_text : "00:00", -1);
    PangoFontDescription *desc = pango_font_description_from_string("Monospace Bold 10");
    pango_layout_set_font_description(layout, desc);
    int tw = 0, th = 0;
    pango_layout_get_pixel_size(layout, &tw, &th);

    const double dot_radius = 3.5;
    const double dot_gap = 7.0;
    double content_w = dot_radius * 2.0 + dot_gap + (double)tw;
    double start_x = (w - content_w) * 0.5;
    if (start_x < 9.0) start_x = 9.0;
    double dot_x = start_x + dot_radius;
    double dot_y = h * 0.5;
    double text_x = dot_x + dot_radius + dot_gap;
    double text_y = (h - (double)th) * 0.5;

    // Status dot radial glow + solid dot + crisp highlight
    if (g_pill.running || g_pill.paused || g_pill.overtime) {
        double halo_peak = (g_pill.overtime && g_pill.pulse) ? 0.46 : 0.30;
        cairo_pattern_t *halo = cairo_pattern_create_radial(dot_x, dot_y, 0.5, dot_x, dot_y, 8.5);
        cairo_pattern_add_color_stop_rgba(halo, 0.0, accent_r, accent_g, accent_b, halo_peak);
        cairo_pattern_add_color_stop_rgba(halo, 1.0, accent_r, accent_g, accent_b, 0.0);
        cairo_set_source(cr, halo);
        cairo_arc(cr, dot_x, dot_y, 8.5, 0.0, 2.0 * M_PI);
        cairo_fill(cr);
        cairo_pattern_destroy(halo);
    }

    cairo_set_source_rgba(cr, accent_r, accent_g, accent_b, accent_a);
    cairo_arc(cr, dot_x, dot_y, dot_radius, 0.0, 2.0 * M_PI);
    cairo_fill(cr);

    cairo_set_source_rgba(cr, 1.0, 1.0, 1.0, 0.24);
    cairo_arc(cr, dot_x - 0.9, dot_y - 0.9, 1.1, 0.0, 2.0 * M_PI);
    cairo_fill(cr);

    // Subtle contrast shadow behind clock digits
    if (g_pill.light) {
        cairo_set_source_rgba(cr, 1.0, 1.0, 1.0, 0.38);
    } else {
        cairo_set_source_rgba(cr, 0.0, 0.0, 0.0, 0.48);
    }
    cairo_move_to(cr, text_x, text_y + 0.8);
    pango_cairo_show_layout(cr, layout);

    // Crisp foreground clock digits
    if (g_pill.light) {
        if (g_pill.overtime) {
            cairo_set_source_rgba(cr, 0.62, 0.10, 0.15, 0.92);
        } else {
            cairo_set_source_rgba(cr, 0.06, 0.09, 0.16, 0.88);
        }
    } else {
        if (g_pill.overtime) {
            cairo_set_source_rgba(cr, 1.0, 0.86, 0.86, 0.94);
        } else {
            cairo_set_source_rgba(cr, 0.97, 0.98, 0.99, 0.90);
        }
    }
    cairo_move_to(cr, text_x, text_y);
    pango_cairo_show_layout(cr, layout);

    pango_font_description_free(desc);
    g_object_unref(layout);

    // Frosted 1px glass rim border
    double rim_r, rim_g, rim_b, rim_a;
    if (!g_pill.running && !g_pill.paused && !g_pill.overtime) {
        if (g_pill.light) {
            rim_r = 1.0; rim_g = 1.0; rim_b = 1.0; rim_a = 0.48;
        } else {
            rim_r = 1.0; rim_g = 1.0; rim_b = 1.0; rim_a = 0.20;
        }
    } else {
        double nr = 1.0, ng = 1.0, nb = 1.0;
        double na = g_pill.light ? 0.44 : 0.34;
        rim_r = nr + (accent_r - nr) * 0.42;
        rim_g = ng + (accent_g - ng) * 0.42;
        rim_b = nb + (accent_b - nb) * 0.42;
        rim_a = na;
    }
    rounded_pill_path(cr, 0.5, 0.5, w - 1.0, h - 1.0);
    cairo_set_line_width(cr, 1.0);
    cairo_set_source_rgba(cr, rim_r, rim_g, rim_b, rim_a);
    cairo_stroke(cr);

    return TRUE;
}

static void on_screen_changed(GtkWidget *widget, GdkScreen *prev_screen, gpointer user_data) {
    (void)prev_screen;
    (void)user_data;
    GdkScreen *screen = gtk_widget_get_screen(widget);
    if (!screen) {
        return;
    }
    GdkVisual *visual = gdk_screen_get_rgba_visual(screen);
    if (visual != NULL) {
        gtk_widget_set_visual(widget, visual);
    }
}

static void on_composited_changed(GdkScreen *screen, gpointer user_data) {
    (void)screen;
    GtkWidget *widget = GTK_WIDGET(user_data);
    if (widget) {
        gtk_widget_queue_draw(widget);
    }
}

static void on_monitors_changed(GObject *obj, gpointer user_data) {
    (void)obj;
    (void)user_data;
    position_pill();
}

static void on_realize(GtkWidget *widget, gpointer user_data) {
    (void)user_data;
    apply_click_through(widget);
    position_pill();
}

static gboolean on_map_event(GtkWidget *widget, GdkEvent *event, gpointer user_data) {
    (void)event;
    (void)user_data;
    apply_click_through(widget);
    position_pill();
    return FALSE;
}

static void on_size_allocate(GtkWidget *widget, GtkAllocation *alloc, gpointer user_data) {
    (void)alloc;
    (void)user_data;
    apply_click_through(widget);
}

static gboolean pill_idle_cb(gpointer user_data) {
    (void)user_data;
    g_atomic_int_set(&g_idle_pending, 0);
    if (goPillIdleTick() != 0) {
        gtk_main_quit();
    }
    return G_SOURCE_REMOVE;
}

int pill_init_window(void) {
    if (!gtk_init_check(NULL, NULL)) {
        return 0;
    }
    gdk_set_program_class("copperlit-pill");

    memset(&g_pill, 0, sizeof(g_pill));
    snprintf(g_pill.clock_text, sizeof(g_pill.clock_text), "00:00");
    g_pill.width = 104;
    g_pill.height = 28;

    GtkWidget *win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    if (!win) {
        return 0;
    }
    g_pill.win = win;

    gtk_window_set_title(GTK_WINDOW(win), "Copperlit Timer Pill");
    gtk_window_set_decorated(GTK_WINDOW(win), FALSE);
    gtk_window_set_resizable(GTK_WINDOW(win), FALSE);
    gtk_window_set_keep_above(GTK_WINDOW(win), TRUE);
    gtk_window_set_accept_focus(GTK_WINDOW(win), FALSE);
    gtk_window_set_focus_on_map(GTK_WINDOW(win), FALSE);
    gtk_window_set_skip_taskbar_hint(GTK_WINDOW(win), TRUE);
    gtk_window_set_skip_pager_hint(GTK_WINDOW(win), TRUE);
    gtk_window_set_type_hint(GTK_WINDOW(win), GDK_WINDOW_TYPE_HINT_NOTIFICATION);
    gtk_window_set_gravity(GTK_WINDOW(win), GDK_GRAVITY_NORTH_WEST);
    gtk_window_stick(GTK_WINDOW(win));
    gtk_widget_set_app_paintable(win, TRUE);
    gtk_widget_set_size_request(win, g_pill.width, g_pill.height);
    gtk_window_set_default_size(GTK_WINDOW(win), g_pill.width, g_pill.height);

    on_screen_changed(win, NULL, NULL);

    g_signal_connect(win, "draw", G_CALLBACK(on_draw), NULL);
    g_signal_connect(win, "screen-changed", G_CALLBACK(on_screen_changed), NULL);
    g_signal_connect(win, "realize", G_CALLBACK(on_realize), NULL);
    g_signal_connect(win, "map-event", G_CALLBACK(on_map_event), NULL);
    g_signal_connect(win, "size-allocate", G_CALLBACK(on_size_allocate), NULL);

    GdkScreen *screen = gtk_widget_get_screen(win);
    if (screen) {
        g_signal_connect(screen, "composited-changed", G_CALLBACK(on_composited_changed), win);
        g_signal_connect(screen, "monitors-changed", G_CALLBACK(on_monitors_changed), NULL);
    }
    return 1;
}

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
) {
    if (!g_pill.win) {
        return;
    }
    int size_changed = (width != g_pill.width || height != g_pill.height);
    int pos_changed = (pos_mode != g_pill.pos_mode);

    snprintf(g_pill.clock_text, sizeof(g_pill.clock_text), "%s", clock_text ? clock_text : "00:00");
    g_pill.running = running;
    g_pill.paused = paused;
    g_pill.overtime = overtime;
    g_pill.mode_down = mode_down;
    g_pill.progress = progress;
    g_pill.pulse = pulse;
    g_pill.light = light;
    g_pill.pos_mode = pos_mode;
    g_pill.width = width;
    g_pill.height = height;

    if (size_changed) {
        gtk_widget_set_size_request(g_pill.win, width, height);
        gtk_window_resize(GTK_WINDOW(g_pill.win), width, height);
    }
    if (!g_pill.shown || size_changed || pos_changed || !g_pill.positioned) {
        position_pill();
    }
    if (!g_pill.shown) {
        gtk_widget_show_all(g_pill.win);
        g_pill.shown = 1;
        position_pill();
    }
    apply_click_through(g_pill.win);
    gtk_widget_queue_draw(g_pill.win);
}

void pill_schedule_idle(void) {
    if (g_atomic_int_compare_and_exchange(&g_idle_pending, 0, 1)) {
        g_idle_add((GSourceFunc)pill_idle_cb, NULL);
    }
}

void pill_run_main(void) {
    gtk_main();
}
