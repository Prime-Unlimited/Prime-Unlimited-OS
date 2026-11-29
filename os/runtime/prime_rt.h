#ifndef PRIME_RT_H
#define PRIME_RT_H

#include <stdint.h>

#define PRIME_RT_MAGIC "PR10"
#define PRIME_RT_ABI_U32 0x00010000u
#define PRIME_RT_HEADER_BYTES 64u
#define PRIME_RT_CAPTURE_FRAMES 16384u
#define PRIME_RT_JC11S_CHANNELS 8u
#define PRIME_RT_RATE 44100u

enum {
    PRIME_RT_STREAM_CAPTURE = 1,
    PRIME_RT_STREAM_BUTTON = 2,
    PRIME_RT_STREAM_ENCODER = 3,
    PRIME_RT_STREAM_MIDI = 4,
    PRIME_RT_STREAM_HARDWARE = 5
};

enum {
    PRIME_RT_HELLO = 1,
    PRIME_RT_SUBSCRIBE = 2,
    PRIME_RT_UNSUBSCRIBE = 3,
    PRIME_RT_STATS = 4,
    PRIME_RT_RESET = 5,
    PRIME_RT_UNKNOWN = 255
};

enum {
    PRIME_RT_FLAG_PASSTHROUGH = 1u,
    PRIME_RT_FLAG_FORMAT = 2u
};

struct prime_rt_stats {
    uint32_t abi;
    uint32_t write_seq;
    uint32_t drops;
    uint32_t subscribers;
    uint32_t overruns;
    uint32_t flags;
    uint32_t reserved0;
    uint32_t reserved1;
};

struct prime_rt_header {
    char magic[4];
    uint16_t abi;
    uint16_t channels;
    uint32_t rate;
    uint32_t frame_bytes;
    uint32_t capacity;
    uint32_t write_seq;
    uint32_t drops;
    uint32_t subscribers;
    uint32_t flags;
    uint32_t reserved[7];
};

struct prime_rt_event {
    uint16_t kind;
    uint16_t code;
    int32_t value;
    uint32_t time_ms;
    uint8_t midi_status;
    uint8_t data1;
    uint8_t data2;
    uint8_t port;
    uint8_t deck;
    uint8_t reserved[15];
};

_Static_assert(sizeof(struct prime_rt_stats) == 32, "stats");
_Static_assert(sizeof(struct prime_rt_header) == 64, "header");
_Static_assert(sizeof(struct prime_rt_event) == 32, "event");

uint32_t prime_rt_abi(void);
int prime_rt_stats(struct prime_rt_stats *out);
uint32_t prime_rt_subscriber_count(void);

#endif
