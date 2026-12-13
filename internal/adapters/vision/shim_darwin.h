// The C face of shim_darwin.m: Apple Vision text recognition on one grey
// picture.
#ifndef MSCT_VISION_SHIM_H
#define MSCT_VISION_SHIM_H

#include <stdint.h>

enum {
	MSCT_READ_OK = 0,
	// Vision did not finish in time.
	MSCT_READ_TIMEOUT = 1,
	// Vision refused; code and detail say more.
	MSCT_READ_FAILED = 2,
};

typedef struct {
	int status;
	long code;
	char detail[256];
	// text is the line read, UTF-8, malloc'd; empty when nothing was read.
	// The caller frees it.
	char *text;
} msct_reading;

// msct_read_line reads the text in a width x height picture of one byte a
// pixel, stride bytes a row. The pixels are copied before it returns.
void msct_read_line(const uint8_t *pix, int width, int height, int stride, double timeout_seconds, msct_reading *out);

#endif
