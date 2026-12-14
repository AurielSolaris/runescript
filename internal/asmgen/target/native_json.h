// Included by native_runtime.c. JSON numbers retain their source spelling
// and objects retain the first position of each key.
typedef struct {
    Bytes *text;
    Array *values;
    Array *keys;
    enum { J_NULL, J_BOOL, J_NUMBER, J_STRING, J_ARRAY, J_OBJECT } kind;
    bool boolean;
} JSON;

typedef struct {
    Bytes *input;
    const Site *site;
    size_t pos;
    size_t depth;
    jmp_buf failure;
} JSONParser;

static JSON *json_new(int kind) {
    JSON *value = allocate(sizeof(*value), 3, 0);
    *value = (JSON){.kind = kind};
    return value;
}

static void array_append(Array *array, uintptr_t value) {
    if (array->size == array->capacity)
        array_reserve(array, array->capacity ? array->capacity * 2 : 8);
    array->items[array->size++] = value;
}

static size_t json_key(JSON *object, Bytes *key) {
    for (size_t i = 0; i < object->keys->size; i++)
        if (compare((Bytes *)(uintptr_t)object->keys->items[i], key) == 0)
            return i;
    return object->keys->size;
}

static size_t encode_rune(unsigned char *out, unsigned rune) {
    if (rune < 0x80) {
        out[0] = (unsigned char)rune;
        return 1;
    }
    size_t width = rune < 0x800 ? 2 : rune < 0x10000 ? 3 : 4;
    for (size_t i = width; i > 1; i--) {
        out[i - 1] = (unsigned char)(0x80 | (rune & 0x3f));
        rune >>= 6;
    }
    out[0] = (unsigned char)((0xf0 << (4 - width)) | rune);
    return width;
}

static _Noreturn void json_parse_error(JSONParser *p, size_t at, const char *reason) {
    char message[128];
    snprintf(message, sizeof(message), "%s at byte %zu", reason, at);
    fail(p->site, message);
    longjmp(p->failure, 1);
}

static _Noreturn void json_unexpected(JSONParser *p) {
    if (p->pos == p->input->size)
        json_parse_error(p, p->pos, "unexpected end of input");
    unsigned rune;
    utf8_width(p->input->data + p->pos, p->input->size - p->pos, &rune);
    char reason[48];
    if (rune < 0x20 || (rune >= 0x7f && rune < 0xa0)) {
        snprintf(reason, sizeof(reason), "unexpected character U+%04X", rune);
    } else {
        unsigned char encoded[5];
        encoded[encode_rune(encoded, rune)] = 0;
        snprintf(reason, sizeof(reason), "unexpected character '%s'", encoded);
    }
    json_parse_error(p, p->pos, reason);
}

static int json_peek(JSONParser *p) {
    return p->pos < p->input->size ? p->input->data[p->pos] : -1;
}

static bool json_take(JSONParser *p, int c) {
    if (json_peek(p) != c)
        return false;
    p->pos++;
    return true;
}

static void json_space(JSONParser *p) {
    for (;;) {
        int c = json_peek(p);
        if (c != ' ' && c != '\t' && c != '\n' && c != '\r')
            return;
        p->pos++;
    }
}

static unsigned json_hex(JSONParser *p, size_t at) {
    if (p->input->size - p->pos < 4)
        json_parse_error(p, p->input->size, "unexpected end of input");
    unsigned value = 0;
    for (int i = 0; i < 4; i++) {
        int c = p->input->data[p->pos++];
        int digit = c >= '0' && c <= '9' ? c - '0' : (c | 32) - 'a' + 10;
        if (!(c >= '0' && c <= '9') && !((c | 32) >= 'a' && (c | 32) <= 'f'))
            json_parse_error(p, at, "invalid escape sequence");
        value = value * 16 + (unsigned)digit;
    }
    return value;
}

static unsigned json_escape(JSONParser *p, size_t at) {
    int c = json_peek(p);
    if (c < 0)
        json_unexpected(p);
    p->pos++;
    switch (c) {
    case '"': case '\\': case '/': return (unsigned)c;
    case 'b': return '\b';
    case 'f': return '\f';
    case 'n': return '\n';
    case 'r': return '\r';
    case 't': return '\t';
    case 'u': {
        unsigned high = json_hex(p, at);
        if (high < 0xd800 || high > 0xdfff)
            return high;
        size_t save = p->pos;
        if (high < 0xdc00 && json_take(p, '\\') && json_take(p, 'u')) {
            unsigned low = json_hex(p, save);
            if (low >= 0xdc00 && low <= 0xdfff)
                return 0x10000 + ((high - 0xd800) << 10) + low - 0xdc00;
        }
        p->pos = save;
        return 0xfffd;
    }
    default:
        json_parse_error(p, at, "invalid escape sequence");
    }
}

static Bytes *json_string(JSONParser *p) {
    // A string's escaped byte length bounds the decoded allocation.
    size_t start = ++p->pos;
    size_t end = start;
    const unsigned char *input = p->input->data;
    while (end < p->input->size && input[end] != '"') {
        if (input[end++] == '\\' && end < p->input->size)
            end++;
    }
    Bytes *value = bytes(end - start);
    size_t length = 0;
    for (;;) {
        int c = json_peek(p);
        if (c < 0)
            json_unexpected(p);
        size_t at = p->pos++;
        if (c == '"')
            break;
        if (c == '\\') {
            length += encode_rune(value->data + length, json_escape(p, at));
        } else if (c < 0x20) {
            char reason[48];
            snprintf(reason, sizeof(reason), "control character U+%04X in a string", c);
            json_parse_error(p, at, reason);
        } else {
            value->data[length++] = (unsigned char)c;
        }
    }
    value->size = length;
    value->data[length] = 0;
    return value;
}

static bool json_digits(JSONParser *p) {
    size_t start = p->pos;
    while (json_peek(p) >= '0' && json_peek(p) <= '9')
        p->pos++;
    return p->pos != start;
}

static JSON *json_value(JSONParser *p);

static JSON *json_container(JSONParser *p, bool object) {
    if (++p->depth > 1000)
        json_parse_error(p, p->pos, "more than 1000 nested arrays and objects");
    p->pos++;
    JSON *result = json_new(object ? J_OBJECT : J_ARRAY);
    result->values = array_new(0, SLOT_REF);
    if (object)
        result->keys = array_new(0, SLOT_REF);
    int close_token = object ? '}' : ']';
    json_space(p);
    if (!json_take(p, close_token)) {
        for (;;) {
            if (object) {
                json_space(p);
                if (json_peek(p) != '"')
                    json_unexpected(p);
                Bytes *key = json_string(p);
                json_space(p);
                if (!json_take(p, ':'))
                    json_unexpected(p);
                JSON *value = json_value(p);
                size_t at = json_key(result, key);
                if (at == result->keys->size) {
                    array_append(result->keys, (uintptr_t)key);
                    array_append(result->values, (uintptr_t)value);
                } else {
                    result->values->items[at] = (uintptr_t)value;
                }
            } else {
                array_append(result->values, (uintptr_t)json_value(p));
            }
            json_space(p);
            if (json_take(p, close_token))
                break;
            if (!json_take(p, ','))
                json_unexpected(p);
        }
    }
    p->depth--;
    return result;
}

static JSON *json_value(JSONParser *p) {
    json_space(p);
    int c = json_peek(p);
    if (c == '{' || c == '[')
        return json_container(p, c == '{');
    if (c == '"') {
        JSON *value = json_new(J_STRING);
        value->text = json_string(p);
        return value;
    }
    if (c == 't' || c == 'f' || c == 'n') {
        const char *word = c == 't' ? "true" : c == 'f' ? "false" : "null";
        for (; *word; word++)
            if (!json_take(p, *word))
                json_unexpected(p);
        JSON *value = json_new(c == 'n' ? J_NULL : J_BOOL);
        value->boolean = c == 't';
        return value;
    }
    if (c != '-' && (c < '0' || c > '9'))
        json_unexpected(p);
    size_t start = p->pos;
    json_take(p, '-');
    if ((!json_take(p, '0') && !json_digits(p)) ||
        (json_take(p, '.') && !json_digits(p)))
        json_parse_error(p, start, "invalid number");
    if (json_take(p, 'e') || json_take(p, 'E')) {
        if (!json_take(p, '+'))
            json_take(p, '-');
        if (!json_digits(p))
            json_parse_error(p, start, "invalid number");
    }
    JSON *value = json_new(J_NUMBER);
    value->text = copy_bytes(p->input->data + start, p->pos - start);
    return value;
}

static JSON *json_parse(const Site *site, Bytes *input) {
    JSONParser *parser = rune_calloc(1, sizeof(*parser));
    if (!parser)
        no_memory();
    parser->input = input;
    parser->site = site;
    if (setjmp(parser->failure)) {
        rune_free(parser);
        return NULL;
    }
    JSON *value = json_value(parser);
    json_space(parser);
    if (parser->pos != input->size)
        json_unexpected(parser);
    rune_free(parser);
    return value;
}

static void json_bytes(rune_buffer *out, const void *src, size_t n) {
    if (!rune_append(out, src, n)) no_memory();
}
static void json_byte(rune_buffer *out, char value) { json_bytes(out, &value, 1); }
static void json_text(rune_buffer *out, const char *s) { json_bytes(out, s, rune_strlen(s)); }

static void json_quote(rune_buffer *out, Bytes *text) {
    json_byte(out, '"');
    for (size_t i = 0; i < text->size;) {
        int c = text->data[i];
        const char *escape = NULL;
        switch (c) {
        case '"': escape = "\\\""; break;
        case '\\': escape = "\\\\"; break;
        case '\b': escape = "\\b"; break;
        case '\f': escape = "\\f"; break;
        case '\n': escape = "\\n"; break;
        case '\r': escape = "\\r"; break;
        case '\t': escape = "\\t"; break;
        }
        if (escape) {
            json_text(out, escape);
            i++;
        } else if (c < 0x20) {
            static const char hex[] = "0123456789abcdef";
            char escape_code[] = {'\\','u','0','0',hex[c >> 4],hex[c & 15]};
            json_bytes(out, escape_code, sizeof(escape_code));
            i++;
        } else {
            unsigned rune;
            size_t width = utf8_width(text->data + i, text->size - i, &rune);
            if (rune == 0xfffd && width == 1)
                json_text(out, "\xef\xbf\xbd");
            else
                json_bytes(out, text->data + i, width);
            i += width;
        }
    }
    json_byte(out, '"');
}

static void json_write(rune_buffer *out, JSON *value) {
    switch (value->kind) {
    case J_NULL: json_text(out, "null"); return;
    case J_BOOL: json_text(out, value->boolean ? "true" : "false"); return;
    case J_STRING: json_quote(out, value->text); return;
    case J_NUMBER: json_bytes(out, value->text->data, value->text->size); return;
    case J_ARRAY: case J_OBJECT: break;
    }
    bool object = value->kind == J_OBJECT;
    json_byte(out, object ? '{' : '[');
    for (size_t i = 0; i < value->values->size; i++) {
        if (i)
            json_byte(out, ',');
        if (object) {
            json_quote(out, (Bytes *)(uintptr_t)value->keys->items[i]);
            json_byte(out, ':');
        }
        json_write(out, (JSON *)(uintptr_t)value->values->items[i]);
    }
    json_byte(out, object ? '}' : ']');
}

static bool json_want(const Site *site, JSON *value, int wanted) {
    if ((int)value->kind == wanted ||
        (wanted == -1 && (value->kind == J_ARRAY || value->kind == J_OBJECT)))
        return true;
    const char *articles[] = {"null", "a bool", "a number", "a string", "an array", "an object"};
    char message[80];
    snprintf(message, sizeof(message), "expected %s, found %s",
             wanted == -1 ? "an array or object" : articles[wanted], articles[value->kind]);
    fail(site, message);
    rs_pending->kind = 2;
    return false;
}

static Slot json_number(const Site *site, JSON *value, bool integer) {
    if (!json_want(site, value, J_NUMBER))
        return 0;
    Bytes *text = value->text;
    errno = 0;
    if (integer) {
        if (rune_strpbrk((const char *)text->data, ".eE")) {
            fail_bytes(site, "", text, " is not an integer");
            rs_pending->kind = 2;
            return 0;
        }
        int64_t n;
        if (rune_parse_i64(text->data, text->size, &n) == RUNE_OK && n >= INT32_MIN && n <= INT32_MAX)
            return (Slot)n;
        fail_bytes(site, "", text, " does not fit in 'int'");
    } else {
        double number;
        if (rune_parse_f64(text->data, text->size, &number) == RUNE_OK &&
            number <= __DBL_MAX__ && number >= -__DBL_MAX__) {
            Slot raw;
            rune_memcpy(&raw, &number, sizeof(raw));
            return raw;
        }
        fail_bytes(site, "", text, " is out of range for float64");
    }
    rs_pending->kind = 1;
    return 0;
}

static uintptr_t json_format(const Site *site, JSON *value, Bytes *missing_key) {
    rune_buffer out = {0};
    if (missing_key) {
        json_text(&out, "no key ");
        json_quote(&out, missing_key);
    } else {
        json_write(&out, value);
    }
    uintptr_t result = missing_key ? fail(site, out.data) : (uintptr_t)copy_bytes(out.data, out.length);
    rune_free(out.data);
    return result;
}

static Slot json_host(int operation, uintptr_t first, uintptr_t second, const Site *site) {
    JSON *value = (JSON *)(uintptr_t)first;
    switch (operation) {
    case JSON_PARSE:
        return (uintptr_t)json_parse(site, (Bytes *)(uintptr_t)first);
    case JSON_STRINGIFY:
        return json_format(site, value, NULL);
    case JSON_LENGTH:
        return json_want(site, value, -1) ? value->values->size : 0;
    case JSON_ITEMS: {
        if (!json_want(site, value, J_ARRAY))
            return 0;
        Array *array = array_new(value->values->size, SLOT_REF);
        if (array->size)
            rune_memcpy(array->items, value->values->items, array->size * sizeof(*array->items));
        return (uintptr_t)array;
    }
    case JSON_GET: {
        if (!json_want(site, value, J_OBJECT))
            return 0;
        Bytes *key = (Bytes *)(uintptr_t)second;
        size_t at = json_key(value, key);
        return at < value->keys->size ? value->values->items[at] : json_format(site, value, key);
    }
    case JSON_INT: case JSON_FLOAT:
        return json_number(site, value, operation == JSON_INT);
    case JSON_BOOL:
        return json_want(site, value, J_BOOL) && value->boolean;
    }
    abort();
}
