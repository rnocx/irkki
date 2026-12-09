//go:build libsignal

#ifndef IRKKI_SIGNAL_SHIM_H
#define IRKKI_SIGNAL_SHIM_H

#include <stddef.h>
#include <stdint.h>

// A whole Signal identity: our keys, the sessions, the identities we have seen
// and the prekeys we have handed out. It lives in memory while a call runs and
// leaves as one opaque blob, so Go never has to implement libsignal's store
// callbacks.
typedef struct sg_ctx sg_ctx;

sg_ctx *sg_new(void);
void sg_free(sg_ctx *c);
int sg_export(sg_ctx *c, uint8_t **out, size_t *len);
sg_ctx *sg_import(const uint8_t *data, size_t len);
void sg_free_bytes(void *p);
const char *sg_error(void);

// A fresh prekey bundle for the other side to start a session against. The
// private halves stay in the context until the session uses them.
int sg_make_bundle(sg_ctx *c, uint64_t now_ms, uint8_t **out, size_t *len);
int sg_process_bundle(sg_ctx *c, const char *peer, const uint8_t *bundle, size_t len, uint64_t now_ms);

// type is 2 for an ordinary message and 3 for the first message of a session.
int sg_encrypt(sg_ctx *c, const char *peer, const uint8_t *pt, size_t n, uint64_t now_ms, uint8_t **out, size_t *len, int *type);
int sg_decrypt(sg_ctx *c, const char *peer, int type, const uint8_t *ct, size_t n, uint8_t **out, size_t *len);

int sg_has_session(sg_ctx *c, const char *peer);
int sg_drop_session(sg_ctx *c, const char *peer);
int sg_forget_identity(sg_ctx *c, const char *peer);
int sg_own_identity(sg_ctx *c, uint8_t **out, size_t *len);
int sg_peer_identity(sg_ctx *c, const char *peer, uint8_t **out, size_t *len);
// The 60 digit safety number for the two identities, as a malloc'd string.
int sg_safety_number(sg_ctx *c, const char *peer, char **out);

#endif
