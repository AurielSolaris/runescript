// Included by native_runtime.c only for programs that call rune.gfx.
#include <dlfcn.h>
#include <math.h>
#include <strings.h>
#include <raylib.h>

#define RAYLIB_FUNCTIONS(F) \
    F(InitWindow) F(IsWindowReady) F(CloseWindow) F(WindowShouldClose) \
    F(SetTargetFPS) F(GetFrameTime) F(BeginDrawing) F(EndDrawing) \
    F(ClearBackground) F(DrawRectangle) F(DrawCircleV) F(DrawLineV) F(DrawText) \
    F(IsKeyDown) F(GetMousePosition) F(IsMouseButtonPressed) F(IsMouseButtonDown)

static struct {
#define DECLARE(name) __typeof__(name) *name;
    RAYLIB_FUNCTIONS(DECLARE)
#undef DECLARE
} raylib;

static void *raylib_handle;
static bool window_open, drawing;

static void graphics_close(void) {
    if (!window_open) return;
    if (drawing) raylib.EndDrawing();
    raylib.CloseWindow();
    drawing = false;
    window_open = false;
}

static void graphics_shutdown(void) {
    graphics_close();
    dlclose(raylib_handle);
}

static bool load_raylib(void) {
    if (raylib_handle) return true;
    void *handle = dlopen(RS_RAYLIB_SONAME, RTLD_NOW | RTLD_LOCAL);
    if (!handle) return false;
#define LOAD(name) raylib.name = (__typeof__(raylib.name))dlsym(handle, #name); \
                   if (!raylib.name) goto missing;
    RAYLIB_FUNCTIONS(LOAD)
#undef LOAD
    if (atexit(graphics_shutdown) != 0) goto missing;
    raylib_handle = handle;
    return true;

missing:
    dlclose(handle);
    return false;
}
#undef RAYLIB_FUNCTIONS

static Slot graphics_float_slot(double value) {
    Slot bits;
    rune_memcpy(&bits, &value, sizeof(bits));
    return bits;
}

static float graphics_float(Slot bits) {
    double value;
    rune_memcpy(&value, &bits, sizeof(value));
    return (float)value;
}

static Color graphics_color(const Slot *fields) {
    return (Color){fields[0], fields[1], fields[2], fields[3]};
}

static Vector2 graphics_vector(const Slot *fields) {
    return (Vector2){graphics_float(fields[0]), graphics_float(fields[1])};
}

static bool graphics_c_string(const Bytes *value) {
    return memchr(value->data, 0, value->size) == NULL;
}

static int graphics_key(const Bytes *value) {
    static const struct { const char *name; int key; } names[] = {
        {"LEFT", KEY_LEFT}, {"RIGHT", KEY_RIGHT}, {"UP", KEY_UP}, {"DOWN", KEY_DOWN},
        {"SPACE", KEY_SPACE}, {"ENTER", KEY_ENTER}, {"ESCAPE", KEY_ESCAPE}, {"TAB", KEY_TAB}
    };
    if (value->size == 1) {
        int key = value->data[0];
        if (key >= 'a' && key <= 'z') key -= 'a' - 'A';
        if ((key >= 'A' && key <= 'Z') || (key >= '0' && key <= '9')) return key;
    }
    if (graphics_c_string(value)) {
        for (size_t i = 0; i < sizeof(names) / sizeof(names[0]); i++) {
            if (!strcasecmp((const char *)value->data, names[i].name)) return names[i].key;
        }
    }
    return 0;
}

// args points just above the reversed arguments on the RuneScript stack.
static Slot graphics_host(int operation, const Slot *args, const Site *site) {
    if (operation == GFX_RGBA || operation == GFX_VECTOR) {
        size_t count = operation == GFX_RGBA ? 4 : 2;
        Slot *fields = allocate(count * sizeof(*fields), 0, 0);
        for (size_t i = 0; i < count; i++) fields[i] = args[-1 - (ptrdiff_t)i];
        return (uintptr_t)fields;
    }
    if (operation == GFX_CLOSE) {
        graphics_close();
        return 0;
    }
    if (operation == GFX_OPEN) {
        if (window_open) return fail(site, "a window is already open");
        int width = (int32_t)args[-1], height = (int32_t)args[-2];
        const Bytes *title = (const Bytes *)(uintptr_t)args[-3];
        if (width <= 0) return fail(site, "width must be positive");
        if (height <= 0) return fail(site, "height must be positive");
        if (!title) return fail(site, "operation requires a non-null value");
        if (!graphics_c_string(title)) return fail(site, "graphics strings cannot contain a zero byte");
        if (!load_raylib()) return fail(site, "raylib not installed");
        raylib.InitWindow(width, height, (const char *)title->data);
        window_open = raylib.IsWindowReady();
        if (!window_open) return fail(site, "could not open a graphics window");
        return 0;
    }

    if (!window_open) return fail(site, "open a window first with gfx.openWindow");
    switch (operation) {
    case GFX_SHOULD_CLOSE:
        return raylib.WindowShouldClose();
    case GFX_SET_FPS:
        if ((int32_t)args[-1] < 0) return fail(site, "frames per second must be non-negative");
        raylib.SetTargetFPS((int32_t)args[-1]);
        return 0;
    case GFX_DELTA_TIME:
        return graphics_float_slot(raylib.GetFrameTime());
    case GFX_BEGIN:
        if (drawing) return fail(site, "a frame is already active");
        raylib.BeginDrawing();
        drawing = true;
        return 0;
    case GFX_KEY_DOWN: {
        Bytes *value = (Bytes *)(uintptr_t)args[-1];
        if (!value) return fail(site, "operation requires a non-null value");
        int key = graphics_key(value);
        if (!key) return fail_bytes(site, "unknown key \"", value, "\"");
        return raylib.IsKeyDown(key);
    }
    case GFX_MOUSE_POSITION: {
        Vector2 position = raylib.GetMousePosition();
        Slot *fields = allocate(2 * sizeof(*fields), 0, 0);
        fields[0] = graphics_float_slot(position.x);
        fields[1] = graphics_float_slot(position.y);
        return (uintptr_t)fields;
    }
    case GFX_MOUSE_PRESSED: case GFX_MOUSE_DOWN: {
        int button = (int32_t)args[-1];
        if (button < 0 || button > 2) return fail(site, "mouse button must be 0 (left), 1 (right), or 2 (middle)");
        return operation == GFX_MOUSE_PRESSED ? raylib.IsMouseButtonPressed(button) : raylib.IsMouseButtonDown(button);
    }
    }

    if (!drawing) return fail(site, "drawing requires an active frame");
    switch (operation) {
    case GFX_END:
        raylib.EndDrawing();
        drawing = false;
        return 0;
    case GFX_CLEAR:
        if (!args[-1]) return fail(site, "operation requires a non-null value");
        raylib.ClearBackground(graphics_color((const Slot *)(uintptr_t)args[-1]));
        return 0;
    case GFX_RECTANGLE: {
        int width = (int32_t)args[-3], height = (int32_t)args[-4];
        if (width <= 0) return fail(site, "width must be positive");
        if (height <= 0) return fail(site, "height must be positive");
        if (!args[-5]) return fail(site, "operation requires a non-null value");
        raylib.DrawRectangle((int32_t)args[-1], (int32_t)args[-2], width, height,
                             graphics_color((const Slot *)(uintptr_t)args[-5]));
        return 0;
    }
    case GFX_CIRCLE: {
        if (!args[-1] || !args[-3]) return fail(site, "operation requires a non-null value");
        Vector2 center = graphics_vector((const Slot *)(uintptr_t)args[-1]);
        float radius = graphics_float(args[-2]);
        if (!isfinite(center.x) || !isfinite(center.y) || !isfinite(radius))
            return fail(site, "coordinates and sizes must be finite");
        if (radius < 0) return fail(site, "radius cannot be negative");
        raylib.DrawCircleV(center, radius, graphics_color((const Slot *)(uintptr_t)args[-3]));
        return 0;
    }
    case GFX_LINE: {
        if (!args[-1] || !args[-2] || !args[-3]) return fail(site, "operation requires a non-null value");
        Vector2 start = graphics_vector((const Slot *)(uintptr_t)args[-1]);
        Vector2 end = graphics_vector((const Slot *)(uintptr_t)args[-2]);
        if (!isfinite(start.x) || !isfinite(start.y) || !isfinite(end.x) || !isfinite(end.y))
            return fail(site, "coordinates and sizes must be finite");
        raylib.DrawLineV(start, end, graphics_color((const Slot *)(uintptr_t)args[-3]));
        return 0;
    }
    case GFX_TEXT: {
        const Bytes *value = (const Bytes *)(uintptr_t)args[-1];
        int size = (int32_t)args[-4];
        if (!value || !args[-5]) return fail(site, "operation requires a non-null value");
        if (!graphics_c_string(value)) return fail(site, "graphics strings cannot contain a zero byte");
        if (size <= 0) return fail(site, "font size must be positive");
        raylib.DrawText((const char *)value->data, (int32_t)args[-2], (int32_t)args[-3], size,
                        graphics_color((const Slot *)(uintptr_t)args[-5]));
        return 0;
    }
    default:
        return fail(site, "unsupported native graphics operation");
    }
}
