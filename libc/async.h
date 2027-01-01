#pragma once
#include <stdint.h>

// A single-threaded timer queue. The caller owns the event storage, supplies
// monotonic timestamps, and keeps an event alive until it leaves the queue.
typedef struct rune_async_event {
    struct rune_async_event *next;
    int64_t deadline;
} rune_async_event;

typedef struct {
    rune_async_event *first, *last;
} rune_async_queue;

static inline void rune_async_enqueue(rune_async_queue *queue, rune_async_event *event, int64_t deadline) {
    event->deadline = deadline;
    if (!queue->last || queue->last->deadline <= deadline) {
        if (queue->last)
            queue->last->next = event;
        else
            queue->first = event;
        queue->last = event;
        event->next = 0;
        return;
    }
    rune_async_event **link = &queue->first;
    while ((*link)->deadline <= deadline)
        link = &(*link)->next;
    event->next = *link;
    *link = event;
}

static inline rune_async_event *rune_async_take_ready(rune_async_queue *queue, int64_t now) {
    rune_async_event *event = queue->first;
    if (!event || event->deadline > now)
        return 0;
    queue->first = event->next;
    if (!queue->first)
        queue->last = 0;
    event->next = 0;
    return event;
}
