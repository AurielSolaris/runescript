#ifndef RUNE_LINUX_UI_GL_H
#define RUNE_LINUX_UI_GL_H

#include <GL/glx.h>
#include <X11/keysym.h>
#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define RUNE_UI_GL_APIS(M) \
    M(XOpenDisplay) M(XCloseDisplay) M(XCreateColormap) M(XFreeColormap) \
    M(XCreateWindow) M(XDestroyWindow) M(XInternAtom) M(XSetWMProtocols) \
    M(XStoreName) M(XMapWindow) M(XNextEvent) M(XLookupString) M(XFree)
#define RUNE_UI_GL_DRAW_APIS(M) \
    M(glXChooseVisual) M(glXCreateContext) M(glXDestroyContext) M(glXMakeCurrent) \
    M(glXSwapBuffers) M(glViewport) M(glGetError) M(glEnable) \
    M(glGenTextures) M(glDeleteTextures) M(glBindTexture) M(glTexParameteri) \
    M(glTexImage2D) M(glBegin) M(glEnd) M(glTexCoord2f) M(glVertex2f)

typedef struct {
    void *gl, *x11;
    Display *display;
    XVisualInfo *visual;
    Colormap colors;
    Window window;
    GLXContext context;
    GLuint texture;
    Atom protocols, delete_window;
    int width, height;
#define RUNE_UI_DECLARE(name) __typeof__(&name) p_##name;
    RUNE_UI_GL_APIS(RUNE_UI_DECLARE)
    RUNE_UI_GL_DRAW_APIS(RUNE_UI_DECLARE)
#undef RUNE_UI_DECLARE
} RuneUIWindow;

static void rune_ui_close_gl(RuneUIWindow *ui) {
    if (!ui) return;
    if (ui->context) {
        if (ui->texture) ui->p_glDeleteTextures(1, &ui->texture);
        ui->p_glXMakeCurrent(ui->display, None, NULL);
        ui->p_glXDestroyContext(ui->display, ui->context);
    }
    if (ui->window) ui->p_XDestroyWindow(ui->display, ui->window);
    if (ui->colors) ui->p_XFreeColormap(ui->display, ui->colors);
    if (ui->visual) ui->p_XFree(ui->visual);
    if (ui->display) ui->p_XCloseDisplay(ui->display);
    if (ui->x11) dlclose(ui->x11);
    if (ui->gl) dlclose(ui->gl);
    free(ui);
}

static const char *rune_ui_open_gl(RuneUIWindow **window, const char *title,
                                   int width, int height) {
    RuneUIWindow *ui = calloc(1, sizeof(*ui));
    if (!ui) return "cannot allocate an OpenGL window";
    const char *error = "system OpenGL (libGL.so.1) is unavailable";
    ui->gl = dlopen("libGL.so.1", RTLD_NOW | RTLD_LOCAL);
    if (!ui->gl) goto failed;
    error = "system X11 (libX11.so.6) is unavailable";
    ui->x11 = dlopen("libX11.so.6", RTLD_NOW | RTLD_LOCAL);
    if (!ui->x11) goto failed;

    error = "system OpenGL or X11 is missing required entry points";
#define RUNE_UI_LOAD_X(name) ui->p_##name = dlsym(ui->x11, #name); if (!ui->p_##name) goto failed;
#define RUNE_UI_LOAD_GL(name) ui->p_##name = dlsym(ui->gl, #name); if (!ui->p_##name) goto failed;
    RUNE_UI_GL_APIS(RUNE_UI_LOAD_X)
    RUNE_UI_GL_DRAW_APIS(RUNE_UI_LOAD_GL)
#undef RUNE_UI_LOAD_X
#undef RUNE_UI_LOAD_GL

    error = "cannot open an X11 display for OpenGL";
    ui->display = ui->p_XOpenDisplay(NULL);
    if (!ui->display) goto failed;
    int screen = DefaultScreen(ui->display);
    int attributes[] = {GLX_RGBA, GLX_DOUBLEBUFFER, GLX_RED_SIZE, 8,
                        GLX_GREEN_SIZE, 8, GLX_BLUE_SIZE, 8, None};
    error = "system OpenGL has no double-buffered GLX visual";
    ui->visual = ui->p_glXChooseVisual(ui->display, screen, attributes);
    if (!ui->visual) goto failed;
    Window root = RootWindow(ui->display, screen);
    ui->colors = ui->p_XCreateColormap(ui->display, root, ui->visual->visual, AllocNone);
    XSetWindowAttributes config = {
        .colormap = ui->colors,
        .event_mask = ExposureMask | KeyPressMask | ButtonReleaseMask | StructureNotifyMask,
    };
    error = "cannot create the desktop window";
    ui->window = ui->p_XCreateWindow(ui->display, root, 0, 0, width, height, 0,
                                   ui->visual->depth, InputOutput, ui->visual->visual,
                                   CWColormap | CWEventMask, &config);
    if (!ui->window) goto failed;
    error = "cannot create or activate an OpenGL context";
    ui->context = ui->p_glXCreateContext(ui->display, ui->visual, NULL, True);
    if (!ui->context || !ui->p_glXMakeCurrent(ui->display, ui->window, ui->context))
        goto failed;
    ui->p_glGenTextures(1, &ui->texture);
    ui->p_glBindTexture(GL_TEXTURE_2D, ui->texture);
    ui->p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
    ui->p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
    ui->p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
    ui->p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
    ui->p_glEnable(GL_TEXTURE_2D);
    error = "cannot initialize the OpenGL presentation texture";
    if (!ui->texture || ui->p_glGetError() != GL_NO_ERROR) goto failed;

    ui->delete_window = ui->p_XInternAtom(ui->display, "WM_DELETE_WINDOW", False);
    ui->protocols = ui->p_XInternAtom(ui->display, "WM_PROTOCOLS", False);
    ui->p_XSetWMProtocols(ui->display, ui->window, &ui->delete_window, 1);
    ui->p_XStoreName(ui->display, ui->window, title);
    ui->p_XMapWindow(ui->display, ui->window);
    ui->width = width;
    ui->height = height;
    *window = ui;
    return NULL;

failed:
    rune_ui_close_gl(ui);
    return error;
}

static int rune_ui_gl_coordinate(int location, int drawable, int logical) {
    if (location < 0) return -1;
    if (location >= drawable) return logical;
    return (int)((int64_t)location * logical / drawable);
}

// Presents a borrowed RGBA frame and waits for an input event. The pixels can
// be released as soon as this call returns.
static const char *rune_ui_frame_gl(RuneUIWindow *ui, int width, int height,
                                    const uint8_t *pixels, char event_text[64]) {
    ui->p_glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA, width, height, 0,
                       GL_RGBA, GL_UNSIGNED_BYTE, pixels);
    for (;;) {
        ui->p_glViewport(0, 0, ui->width, ui->height);
        ui->p_glBegin(GL_QUADS);
        ui->p_glTexCoord2f(0.f, 0.f);
        ui->p_glVertex2f(-1.f, 1.f);
        ui->p_glTexCoord2f(0.f, 1.f);
        ui->p_glVertex2f(-1.f, -1.f);
        ui->p_glTexCoord2f(1.f, 1.f);
        ui->p_glVertex2f(1.f, -1.f);
        ui->p_glTexCoord2f(1.f, 0.f);
        ui->p_glVertex2f(1.f, 1.f);
        ui->p_glEnd();
        if (ui->p_glGetError() != GL_NO_ERROR)
            return "OpenGL could not present the RGBA frame";
        ui->p_glXSwapBuffers(ui->display, ui->window);

        for (;;) {
            XEvent event;
            ui->p_XNextEvent(ui->display, &event);
            if (event.type == DestroyNotify) {
                ui->window = 0;
                strcpy(event_text, "close");
                return NULL;
            }
            if (event.type == ClientMessage && event.xclient.message_type == ui->protocols &&
                (Atom)event.xclient.data.l[0] == ui->delete_window) {
                strcpy(event_text, "close");
                return NULL;
            }
            if (event.type == ConfigureNotify) {
                ui->width = event.xconfigure.width;
                ui->height = event.xconfigure.height;
                break;
            }
            if (event.type == Expose && event.xexpose.count == 0) break;
            if (event.type == ButtonRelease) {
                XButtonEvent *button = &event.xbutton;
                int x = rune_ui_gl_coordinate(button->x, ui->width, width);
                int y = rune_ui_gl_coordinate(button->y, ui->height, height);
                if (button->button == Button1) {
                    snprintf(event_text, 64, "click %d %d", x, y);
                    return NULL;
                }
                if (button->button == Button4 || button->button == Button5) {
                    snprintf(event_text, 64, "scroll %d %d %d", x, y,
                             button->button == Button4 ? -1 : 1);
                    return NULL;
                }
            }
            if (event.type == KeyPress) {
                KeySym key = NoSymbol;
                char chars[16];
                int n = ui->p_XLookupString(&event.xkey, chars, sizeof(chars), &key, NULL);
                const char *kind = NULL;
                switch (key) {
                case XK_Escape: kind = "close"; break;
                case XK_BackSpace: kind = "backspace"; break;
                case XK_Return: case XK_KP_Enter: kind = "enter"; break;
                case XK_Tab: case XK_ISO_Left_Tab: kind = "tab"; break;
                }
                if (kind) {
                    strcpy(event_text, kind);
                    return NULL;
                }
                if (n == 1 && chars[0] >= 32 && chars[0] <= 126) {
                    snprintf(event_text, 64, "text %c", chars[0]);
                    return NULL;
                }
            }
        }
    }
}

#undef RUNE_UI_GL_APIS
#undef RUNE_UI_GL_DRAW_APIS
#endif
