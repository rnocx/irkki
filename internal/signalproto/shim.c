//go:build libsignal

#include "shim.h"

#include <signal_ffi.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>

enum { K_SESSION = 1, K_IDENT, K_PREKEY, K_SIGNED, K_KYBER };

struct ent {
	int kind;
	uint32_t id;
	char *name;
	uint8_t *data;
	size_t len;
	struct ent *next;
};

struct sg_ctx {
	uint8_t *priv; // serialized identity private key
	size_t privlen;
	uint32_t regid;
	uint32_t next_id;
	struct ent *ents;
};

static _Thread_local char errbuf[256];

static void set_msg(const char *m) {
	strncpy(errbuf, m, sizeof errbuf - 1);
	errbuf[sizeof errbuf - 1] = 0;
}

const char *sg_error(void) { return errbuf; }

// fail consumes a libsignal error and keeps its message. It returns -1 so a
// failing call can be written as "return fail(...)".
static int fail(SignalFfiError *e) {
	if (!e) return 0;
	SignalCStringPtr s = NULL;
	SignalFfiError *e2 = signal_error_get_message(&s, e);
	if (!e2 && s) {
		set_msg((const char *)s);
		signal_free_string(s);
	} else {
		set_msg("libsignal error");
		if (e2) signal_error_free(e2);
	}
	signal_error_free(e);
	return -1;
}

#define CK(call)                          \
	do {                                  \
		SignalFfiError *_e = (call);      \
		if (_e) { rc = fail(_e); goto done; } \
	} while (0)

static SignalBorrowedBuffer bb(const uint8_t *p, size_t n) {
	SignalBorrowedBuffer b = {p, n};
	return b;
}

static uint8_t *dup(const uint8_t *p, size_t n) {
	uint8_t *q = malloc(n ? n : 1);
	if (q && n) memcpy(q, p, n);
	return q;
}

static char *dupstr(const char *s) {
	size_t n = strlen(s);
	char *q = malloc(n + 1);
	if (q) memcpy(q, s, n + 1);
	return q;
}

void sg_free_bytes(void *p) { free(p); }

/* ---- entity list -------------------------------------------------------- */

static struct ent *find(sg_ctx *c, int kind, uint32_t id, const char *name) {
	for (struct ent *e = c->ents; e; e = e->next)
		if (e->kind == kind && e->id == id && ((!e->name && !name) || (e->name && name && !strcmp(e->name, name))))
			return e;
	return NULL;
}

static void drop(sg_ctx *c, int kind, uint32_t id, const char *name) {
	for (struct ent **p = &c->ents; *p; p = &(*p)->next) {
		struct ent *e = *p;
		if (e->kind == kind && e->id == id && ((!e->name && !name) || (e->name && name && !strcmp(e->name, name)))) {
			*p = e->next;
			free(e->name);
			free(e->data);
			free(e);
			return;
		}
	}
}

static int put(sg_ctx *c, int kind, uint32_t id, const char *name, const uint8_t *data, size_t len) {
	struct ent *e = find(c, kind, id, name);
	uint8_t *copy = dup(data, len);
	if (!copy) return -1;
	if (e) {
		free(e->data);
	} else {
		e = calloc(1, sizeof *e);
		if (!e) { free(copy); return -1; }
		e->kind = kind;
		e->id = id;
		e->name = name ? dupstr(name) : NULL;
		e->next = c->ents;
		c->ents = e;
	}
	e->data = copy;
	e->len = len;
	return 0;
}

// trim keeps only the newest few of each prekey kind, so bundles that were
// never used don't pile up forever.
static void trim(sg_ctx *c, int kind, int keep) {
	for (;;) {
		int n = 0;
		struct ent *oldest = NULL;
		for (struct ent *e = c->ents; e; e = e->next)
			if (e->kind == kind) {
				n++;
				if (!oldest || e->id < oldest->id) oldest = e;
			}
		if (n <= keep || !oldest) return;
		drop(c, kind, oldest->id, NULL);
	}
}

static char *addr_name(SignalMutPointerProtocolAddress a) {
	SignalCStringPtr s = NULL;
	SignalConstPointerProtocolAddress ca = {a.raw};
	SignalFfiError *e = signal_address_get_name(&s, ca);
	if (e) { fail(e); return NULL; }
	char *r = dupstr((const char *)s);
	signal_free_string(s);
	return r;
}

/* ---- store callbacks ----------------------------------------------------- */

static int32_t cb_get_keypair(void *ctx, SignalPairOfMutPointerPrivateKeyMutPointerPublicKey *out) {
	sg_ctx *c = ctx;
	SignalMutPointerPrivateKey k = {0};
	SignalMutPointerPublicKey p = {0};
	SignalFfiError *e = signal_privatekey_deserialize(&k, bb(c->priv, c->privlen));
	if (e) { fail(e); return -1; }
	SignalConstPointerPrivateKey ck = {k.raw};
	e = signal_privatekey_get_public_key(&p, ck);
	if (e) { signal_privatekey_destroy(k); fail(e); return -1; }
	out->first = k;
	out->second = p;
	return 0;
}

static int32_t cb_get_regid(void *ctx, uint32_t *out) {
	*out = ((sg_ctx *)ctx)->regid;
	return 0;
}

static int32_t cb_get_identity(void *ctx, SignalMutPointerPublicKey *out, SignalMutPointerProtocolAddress a) {
	sg_ctx *c = ctx;
	char *name = addr_name(a);
	signal_address_destroy(a);
	out->raw = NULL;
	if (!name) return -1;
	struct ent *e = find(c, K_IDENT, 0, name);
	free(name);
	if (!e) return 0;
	SignalFfiError *err = signal_publickey_deserialize(out, bb(e->data, e->len));
	if (err) { fail(err); return -1; }
	return 0;
}

static int serialize_pub(SignalMutPointerPublicKey k, uint8_t **out, size_t *len) {
	SignalOwnedBuffer b = {0};
	SignalConstPointerPublicKey ck = {k.raw};
	SignalFfiError *e = signal_publickey_serialize(&b, ck);
	if (e) return fail(e);
	*out = dup(b.base, b.length);
	*len = b.length;
	signal_free_buffer(b.base, b.length);
	return *out ? 0 : -1;
}

static int32_t cb_save_identity(void *ctx, uint8_t *result, SignalMutPointerProtocolAddress a, SignalMutPointerPublicKey k) {
	sg_ctx *c = ctx;
	char *name = addr_name(a);
	signal_address_destroy(a);
	uint8_t *data = NULL;
	size_t n = 0;
	int rc = name ? serialize_pub(k, &data, &n) : -1;
	signal_publickey_destroy(k);
	if (rc) { free(name); return -1; }
	struct ent *old = find(c, K_IDENT, 0, name);
	*result = (old && (old->len != n || memcmp(old->data, data, n))) ? SignalIdentityChangeReplacedExisting : SignalIdentityChangeNewOrUnchanged;
	rc = put(c, K_IDENT, 0, name, data, n);
	free(name);
	free(data);
	return rc ? -1 : 0;
}

// Trust on first use. A key that differs from the one we saved is refused until
// the caller forgets the old one, which is the user's decision to make.
static int32_t cb_is_trusted(void *ctx, bool *result, SignalMutPointerProtocolAddress a, SignalMutPointerPublicKey k, uint32_t direction) {
	(void)direction;
	sg_ctx *c = ctx;
	char *name = addr_name(a);
	signal_address_destroy(a);
	uint8_t *data = NULL;
	size_t n = 0;
	int rc = name ? serialize_pub(k, &data, &n) : -1;
	signal_publickey_destroy(k);
	if (rc) { free(name); return -1; }
	struct ent *old = find(c, K_IDENT, 0, name);
	*result = !old || (old->len == n && !memcmp(old->data, data, n));
	free(name);
	free(data);
	return 0;
}

static int32_t cb_record_identity(void *ctx, SignalMutPointerProtocolAddress a, SignalMutPointerPublicKey k) {
	uint8_t r;
	return cb_save_identity(ctx, &r, a, k);
}

static void cb_destroy(void *ctx) { (void)ctx; }

static int32_t cb_load_session(void *ctx, SignalMutPointerSessionRecord *out, SignalMutPointerProtocolAddress a) {
	sg_ctx *c = ctx;
	char *name = addr_name(a);
	signal_address_destroy(a);
	out->raw = NULL;
	if (!name) return -1;
	struct ent *e = find(c, K_SESSION, 0, name);
	free(name);
	if (!e) return 0;
	SignalFfiError *err = signal_session_record_deserialize(out, bb(e->data, e->len));
	if (err) { fail(err); return -1; }
	return 0;
}

static int32_t cb_store_session(void *ctx, SignalMutPointerProtocolAddress a, SignalMutPointerSessionRecord r) {
	sg_ctx *c = ctx;
	char *name = addr_name(a);
	signal_address_destroy(a);
	SignalOwnedBuffer b = {0};
	SignalConstPointerSessionRecord cr = {r.raw};
	SignalFfiError *e = signal_session_record_serialize(&b, cr);
	signal_session_record_destroy(r);
	if (e || !name) { free(name); return e ? fail(e) : -1; }
	int rc = put(c, K_SESSION, 0, name, b.base, b.length);
	signal_free_buffer(b.base, b.length);
	free(name);
	return rc ? -1 : 0;
}

static int32_t cb_load_prekey(void *ctx, SignalMutPointerPreKeyRecord *out, uint32_t id) {
	struct ent *e = find(ctx, K_PREKEY, id, NULL);
	out->raw = NULL;
	if (!e) return -1;
	SignalFfiError *err = signal_pre_key_record_deserialize(out, bb(e->data, e->len));
	return err ? fail(err) : 0;
}

static int32_t cb_store_prekey(void *ctx, uint32_t id, SignalMutPointerPreKeyRecord r) {
	SignalOwnedBuffer b = {0};
	SignalConstPointerPreKeyRecord cr = {r.raw};
	SignalFfiError *e = signal_pre_key_record_serialize(&b, cr);
	signal_pre_key_record_destroy(r);
	if (e) return fail(e);
	int rc = put(ctx, K_PREKEY, id, NULL, b.base, b.length);
	signal_free_buffer(b.base, b.length);
	return rc ? -1 : 0;
}

static int32_t cb_remove_prekey(void *ctx, uint32_t id) {
	drop(ctx, K_PREKEY, id, NULL);
	return 0;
}

static int32_t cb_load_signed(void *ctx, SignalMutPointerSignedPreKeyRecord *out, uint32_t id) {
	struct ent *e = find(ctx, K_SIGNED, id, NULL);
	out->raw = NULL;
	if (!e) return -1;
	SignalFfiError *err = signal_signed_pre_key_record_deserialize(out, bb(e->data, e->len));
	return err ? fail(err) : 0;
}

static int32_t cb_store_signed(void *ctx, uint32_t id, SignalMutPointerSignedPreKeyRecord r) {
	SignalOwnedBuffer b = {0};
	SignalConstPointerSignedPreKeyRecord cr = {r.raw};
	SignalFfiError *e = signal_signed_pre_key_record_serialize(&b, cr);
	signal_signed_pre_key_record_destroy(r);
	if (e) return fail(e);
	int rc = put(ctx, K_SIGNED, id, NULL, b.base, b.length);
	signal_free_buffer(b.base, b.length);
	return rc ? -1 : 0;
}

static int32_t cb_load_kyber(void *ctx, SignalMutPointerKyberPreKeyRecord *out, uint32_t id) {
	struct ent *e = find(ctx, K_KYBER, id, NULL);
	out->raw = NULL;
	if (!e) return -1;
	SignalFfiError *err = signal_kyber_pre_key_record_deserialize(out, bb(e->data, e->len));
	return err ? fail(err) : 0;
}

static int32_t cb_store_kyber(void *ctx, uint32_t id, SignalMutPointerKyberPreKeyRecord r) {
	SignalOwnedBuffer b = {0};
	SignalConstPointerKyberPreKeyRecord cr = {r.raw};
	SignalFfiError *e = signal_kyber_pre_key_record_serialize(&b, cr);
	signal_kyber_pre_key_record_destroy(r);
	if (e) return fail(e);
	int rc = put(ctx, K_KYBER, id, NULL, b.base, b.length);
	signal_free_buffer(b.base, b.length);
	return rc ? -1 : 0;
}

// Our Kyber prekeys are single use, so using one retires it.
static int32_t cb_kyber_used(void *ctx, uint32_t id, uint32_t signed_id, SignalMutPointerPublicKey base) {
	(void)signed_id;
	signal_publickey_destroy(base);
	drop(ctx, K_KYBER, id, NULL);
	return 0;
}

typedef struct {
	SignalFfiSessionStoreStruct session;
	SignalFfiIdentityKeyStoreStruct identity;
	SignalFfiPreKeyStoreStruct prekey;
	SignalFfiSignedPreKeyStoreStruct signed_;
	SignalFfiKyberPreKeyStoreStruct kyber;
} stores;

static void init_stores(sg_ctx *c, stores *s) {
	memset(s, 0, sizeof *s);
	s->session.ctx = c;
	s->session.load_session = cb_load_session;
	s->session.store_session = cb_store_session;
	s->session.destroy = cb_destroy;
	s->identity.ctx = c;
	s->identity.get_local_identity_key_pair = cb_get_keypair;
	s->identity.get_local_registration_id = cb_get_regid;
	s->identity.get_identity_key = cb_get_identity;
	s->identity.save_identity_key = cb_save_identity;
	s->identity.is_trusted_identity = cb_is_trusted;
	s->identity.record_received_identity_key = cb_record_identity;
	s->identity.destroy = cb_destroy;
	s->prekey.ctx = c;
	s->prekey.load_pre_key = cb_load_prekey;
	s->prekey.store_pre_key = cb_store_prekey;
	s->prekey.remove_pre_key = cb_remove_prekey;
	s->prekey.destroy = cb_destroy;
	s->signed_.ctx = c;
	s->signed_.load_signed_pre_key = cb_load_signed;
	s->signed_.store_signed_pre_key = cb_store_signed;
	s->signed_.destroy = cb_destroy;
	s->kyber.ctx = c;
	s->kyber.load_kyber_pre_key = cb_load_kyber;
	s->kyber.store_kyber_pre_key = cb_store_kyber;
	s->kyber.mark_kyber_pre_key_used = cb_kyber_used;
	s->kyber.destroy = cb_destroy;
}

/* ---- context ------------------------------------------------------------- */

sg_ctx *sg_new(void) {
	sg_ctx *c = calloc(1, sizeof *c);
	if (!c) return NULL;
	int rc = 0;
	SignalMutPointerPrivateKey k = {0};
	SignalOwnedBuffer b = {0};
	CK(signal_privatekey_generate(&k));
	SignalConstPointerPrivateKey ck = {k.raw};
	CK(signal_privatekey_serialize(&b, ck));
	c->priv = dup(b.base, b.length);
	c->privlen = b.length;
	// A registration id only has to be stable and nonzero for our own use.
	c->regid = 1;
	c->next_id = 1;
done:
	if (b.base) signal_free_buffer(b.base, b.length);
	if (k.raw) signal_privatekey_destroy(k);
	if (rc || !c->priv) { sg_free(c); return NULL; }
	return c;
}

void sg_free(sg_ctx *c) {
	if (!c) return;
	while (c->ents) drop(c, c->ents->kind, c->ents->id, c->ents->name);
	if (c->priv) {
		memset(c->priv, 0, c->privlen);
		free(c->priv);
	}
	free(c);
}

static void w32(uint8_t **p, uint32_t v) {
	(*p)[0] = v;
	(*p)[1] = v >> 8;
	(*p)[2] = v >> 16;
	(*p)[3] = v >> 24;
	*p += 4;
}

static int r32(const uint8_t **p, const uint8_t *end, uint32_t *v) {
	if (end - *p < 4) return -1;
	*v = (uint32_t)(*p)[0] | (uint32_t)(*p)[1] << 8 | (uint32_t)(*p)[2] << 16 | (uint32_t)(*p)[3] << 24;
	*p += 4;
	return 0;
}

int sg_export(sg_ctx *c, uint8_t **out, size_t *len) {
	size_t n = 4 + 4 + 4 + 4 + c->privlen + 4;
	uint32_t count = 0;
	for (struct ent *e = c->ents; e; e = e->next) {
		n += 1 + 4 + 4 + (e->name ? strlen(e->name) : 0) + 4 + e->len;
		count++;
	}
	uint8_t *buf = malloc(n), *p = buf;
	if (!buf) return -1;
	memcpy(p, "SGS1", 4);
	p += 4;
	w32(&p, c->regid);
	w32(&p, c->next_id);
	w32(&p, (uint32_t)c->privlen);
	memcpy(p, c->priv, c->privlen);
	p += c->privlen;
	w32(&p, count);
	for (struct ent *e = c->ents; e; e = e->next) {
		size_t nl = e->name ? strlen(e->name) : 0;
		*p++ = (uint8_t)e->kind;
		w32(&p, e->id);
		w32(&p, (uint32_t)nl);
		if (nl) memcpy(p, e->name, nl);
		p += nl;
		w32(&p, (uint32_t)e->len);
		memcpy(p, e->data, e->len);
		p += e->len;
	}
	*out = buf;
	*len = n;
	return 0;
}

sg_ctx *sg_import(const uint8_t *data, size_t len) {
	const uint8_t *p = data, *end = data + len;
	uint32_t regid, next, pl, count;
	if (len < 4 || memcmp(p, "SGS1", 4)) { set_msg("not a saved Signal state"); return NULL; }
	p += 4;
	if (r32(&p, end, &regid) || r32(&p, end, &next) || r32(&p, end, &pl) || (size_t)(end - p) < pl) { set_msg("saved Signal state is truncated"); return NULL; }
	sg_ctx *c = calloc(1, sizeof *c);
	if (!c) return NULL;
	c->regid = regid;
	c->next_id = next ? next : 1;
	c->priv = dup(p, pl);
	c->privlen = pl;
	p += pl;
	if (r32(&p, end, &count)) goto bad;
	for (uint32_t i = 0; i < count; i++) {
		if (end - p < 1) goto bad;
		int kind = *p++;
		uint32_t id, nl, dl;
		if (r32(&p, end, &id) || r32(&p, end, &nl) || (size_t)(end - p) < nl) goto bad;
		char *name = NULL;
		if (nl) {
			name = malloc(nl + 1);
			if (!name) goto bad;
			memcpy(name, p, nl);
			name[nl] = 0;
		}
		p += nl;
		if (r32(&p, end, &dl) || (size_t)(end - p) < dl) { free(name); goto bad; }
		int rc = put(c, kind, id, name, p, dl);
		free(name);
		if (rc) goto bad;
		p += dl;
	}
	return c;
bad:
	set_msg("saved Signal state is damaged");
	sg_free(c);
	return NULL;
}

/* ---- bundles ------------------------------------------------------------- */

typedef struct {
	uint8_t *p;
	size_t n, cap;
} wbuf;

static int wput(wbuf *w, const void *d, size_t n) {
	if (w->n + n > w->cap) {
		size_t cap = (w->cap ? w->cap * 2 : 256);
		while (cap < w->n + n) cap *= 2;
		uint8_t *q = realloc(w->p, cap);
		if (!q) return -1;
		w->p = q;
		w->cap = cap;
	}
	memcpy(w->p + w->n, d, n);
	w->n += n;
	return 0;
}

static int wu32(wbuf *w, uint32_t v) {
	uint8_t b[4] = {v, v >> 8, v >> 16, v >> 24};
	return wput(w, b, 4);
}

static int wblob(wbuf *w, const uint8_t *d, size_t n) { return wu32(w, (uint32_t)n) || wput(w, d, n); }

int sg_make_bundle(sg_ctx *c, uint64_t now_ms, uint8_t **out, size_t *len) {
	int rc = 0;
	wbuf w = {0};
	SignalMutPointerPrivateKey ident = {0}, pk = {0}, spk = {0};
	SignalMutPointerPublicKey ident_pub = {0}, pk_pub = {0}, spk_pub = {0};
	SignalMutPointerPreKeyRecord prec = {0};
	SignalMutPointerSignedPreKeyRecord srec = {0};
	SignalMutPointerKyberKeyPair kp = {0};
	SignalMutPointerKyberPublicKey kpub = {0};
	SignalMutPointerKyberPreKeyRecord krec = {0};
	SignalOwnedBuffer sig = {0}, ksig = {0}, tmp = {0};
	uint8_t *ident_b = NULL, *pk_b = NULL, *spk_b = NULL, *kpub_b = NULL, *rec_b = NULL;
	size_t ident_n = 0, pk_n = 0, spk_n = 0, kpub_n = 0, rec_n = 0;
	uint32_t pid = c->next_id++, sid = c->next_id++, kid = c->next_id++;

	CK(signal_privatekey_deserialize(&ident, bb(c->priv, c->privlen)));
	SignalConstPointerPrivateKey cident = {ident.raw};
	CK(signal_privatekey_get_public_key(&ident_pub, cident));
	if (serialize_pub(ident_pub, &ident_b, &ident_n)) { rc = -1; goto done; }

	// One-time EC prekey.
	CK(signal_privatekey_generate(&pk));
	SignalConstPointerPrivateKey cpk = {pk.raw};
	CK(signal_privatekey_get_public_key(&pk_pub, cpk));
	SignalConstPointerPublicKey cpk_pub = {pk_pub.raw};
	CK(signal_pre_key_record_new(&prec, pid, cpk_pub, cpk));
	SignalConstPointerPreKeyRecord cprec = {prec.raw};
	CK(signal_pre_key_record_serialize(&tmp, cprec));
	rec_b = dup(tmp.base, tmp.length);
	rec_n = tmp.length;
	signal_free_buffer(tmp.base, tmp.length);
	tmp.base = NULL;
	if (!rec_b || put(c, K_PREKEY, pid, NULL, rec_b, rec_n)) { rc = -1; goto done; }
	free(rec_b);
	rec_b = NULL;
	if (serialize_pub(pk_pub, &pk_b, &pk_n)) { rc = -1; goto done; }

	// Signed EC prekey.
	CK(signal_privatekey_generate(&spk));
	SignalConstPointerPrivateKey cspk = {spk.raw};
	CK(signal_privatekey_get_public_key(&spk_pub, cspk));
	if (serialize_pub(spk_pub, &spk_b, &spk_n)) { rc = -1; goto done; }
	CK(signal_privatekey_sign(&sig, cident, bb(spk_b, spk_n)));
	SignalConstPointerPublicKey cspk_pub = {spk_pub.raw};
	CK(signal_signed_pre_key_record_new(&srec, sid, now_ms, cspk_pub, cspk, bb(sig.base, sig.length)));
	SignalConstPointerSignedPreKeyRecord csrec = {srec.raw};
	CK(signal_signed_pre_key_record_serialize(&tmp, csrec));
	rec_b = dup(tmp.base, tmp.length);
	rec_n = tmp.length;
	signal_free_buffer(tmp.base, tmp.length);
	tmp.base = NULL;
	if (!rec_b || put(c, K_SIGNED, sid, NULL, rec_b, rec_n)) { rc = -1; goto done; }
	free(rec_b);
	rec_b = NULL;

	// Post-quantum prekey.
	CK(signal_kyber_key_pair_generate(&kp));
	SignalConstPointerKyberKeyPair ckp = {kp.raw};
	CK(signal_kyber_key_pair_get_public_key(&kpub, ckp));
	SignalConstPointerKyberPublicKey ckpub = {kpub.raw};
	CK(signal_kyber_public_key_serialize(&tmp, ckpub));
	kpub_b = dup(tmp.base, tmp.length);
	kpub_n = tmp.length;
	signal_free_buffer(tmp.base, tmp.length);
	tmp.base = NULL;
	if (!kpub_b) { rc = -1; goto done; }
	CK(signal_privatekey_sign(&ksig, cident, bb(kpub_b, kpub_n)));
	CK(signal_kyber_pre_key_record_new(&krec, kid, now_ms, ckp, bb(ksig.base, ksig.length)));
	SignalConstPointerKyberPreKeyRecord ckrec = {krec.raw};
	CK(signal_kyber_pre_key_record_serialize(&tmp, ckrec));
	rec_b = dup(tmp.base, tmp.length);
	rec_n = tmp.length;
	signal_free_buffer(tmp.base, tmp.length);
	tmp.base = NULL;
	if (!rec_b || put(c, K_KYBER, kid, NULL, rec_b, rec_n)) { rc = -1; goto done; }

	trim(c, K_PREKEY, 8);
	trim(c, K_SIGNED, 8);
	trim(c, K_KYBER, 8);

	if (wu32(&w, c->regid) || wu32(&w, 1) || wu32(&w, pid) || wblob(&w, pk_b, pk_n) || wu32(&w, sid) || wblob(&w, spk_b, spk_n) ||
	    wblob(&w, sig.base, sig.length) || wblob(&w, ident_b, ident_n) || wu32(&w, kid) || wblob(&w, kpub_b, kpub_n) ||
	    wblob(&w, ksig.base, ksig.length)) {
		rc = -1;
		goto done;
	}
	*out = w.p;
	*len = w.n;
	w.p = NULL;
done:
	free(w.p);
	free(ident_b);
	free(pk_b);
	free(spk_b);
	free(kpub_b);
	free(rec_b);
	if (sig.base) signal_free_buffer(sig.base, sig.length);
	if (ksig.base) signal_free_buffer(ksig.base, ksig.length);
	if (ident.raw) signal_privatekey_destroy(ident);
	if (pk.raw) signal_privatekey_destroy(pk);
	if (spk.raw) signal_privatekey_destroy(spk);
	if (ident_pub.raw) signal_publickey_destroy(ident_pub);
	if (pk_pub.raw) signal_publickey_destroy(pk_pub);
	if (spk_pub.raw) signal_publickey_destroy(spk_pub);
	if (prec.raw) signal_pre_key_record_destroy(prec);
	if (srec.raw) signal_signed_pre_key_record_destroy(srec);
	if (kp.raw) signal_kyber_key_pair_destroy(kp);
	if (kpub.raw) signal_kyber_public_key_destroy(kpub);
	if (krec.raw) signal_kyber_pre_key_record_destroy(krec);
	if (rc && !errbuf[0]) set_msg("out of memory");
	return rc;
}

static int rblob(const uint8_t **p, const uint8_t *end, const uint8_t **d, uint32_t *n) {
	if (r32(p, end, n) || (size_t)(end - *p) < *n) return -1;
	*d = *p;
	*p += *n;
	return 0;
}

static SignalMutPointerProtocolAddress make_addr(const char *name, int *rc) {
	SignalMutPointerProtocolAddress a = {0};
	SignalFfiError *e = signal_address_new(&a, (const int8_t *)name, 1);
	if (e) *rc = fail(e);
	return a;
}

int sg_process_bundle(sg_ctx *c, const char *peer, const uint8_t *data, size_t len, uint64_t now_ms) {
	int rc = 0;
	const uint8_t *p = data, *end = data + len;
	uint32_t regid, dev, pid, sid, kid, n1, n2, n3, n4, n5, n6;
	const uint8_t *pkb, *spkb, *sigb, *idb, *kb, *ksb;
	SignalMutPointerPublicKey pk = {0}, spk = {0}, id = {0};
	SignalMutPointerKyberPublicKey kpub = {0};
	SignalMutPointerPreKeyBundle bundle = {0};
	SignalMutPointerProtocolAddress addr = {0}, local = {0};
	if (r32(&p, end, &regid) || r32(&p, end, &dev) || r32(&p, end, &pid) || rblob(&p, end, &pkb, &n1) || r32(&p, end, &sid) ||
	    rblob(&p, end, &spkb, &n2) || rblob(&p, end, &sigb, &n3) || rblob(&p, end, &idb, &n4) || r32(&p, end, &kid) ||
	    rblob(&p, end, &kb, &n5) || rblob(&p, end, &ksb, &n6)) {
		set_msg("prekey bundle is malformed");
		return -1;
	}
	CK(signal_publickey_deserialize(&pk, bb(pkb, n1)));
	CK(signal_publickey_deserialize(&spk, bb(spkb, n2)));
	CK(signal_publickey_deserialize(&id, bb(idb, n4)));
	CK(signal_kyber_public_key_deserialize(&kpub, bb(kb, n5)));
	SignalConstPointerPublicKey cpk = {pk.raw}, cspk = {spk.raw}, cid = {id.raw};
	SignalConstPointerKyberPublicKey ckpub = {kpub.raw};
	CK(signal_pre_key_bundle_new(&bundle, regid, dev, pid, cpk, sid, cspk, bb(sigb, n3), cid, kid, ckpub, bb(ksb, n6)));
	addr = make_addr(peer, &rc);
	if (rc) goto done;
	local = make_addr("irkki-local", &rc);
	if (rc) goto done;
	stores s;
	init_stores(c, &s);
	SignalConstPointerPreKeyBundle cb = {bundle.raw};
	SignalConstPointerProtocolAddress caddr = {addr.raw}, clocal = {local.raw};
	SignalConstPointerFfiSessionStoreStruct cs = {&s.session};
	SignalConstPointerFfiIdentityKeyStoreStruct ci = {&s.identity};
	CK(signal_process_prekey_bundle(cb, caddr, clocal, cs, ci, now_ms));
done:
	if (pk.raw) signal_publickey_destroy(pk);
	if (spk.raw) signal_publickey_destroy(spk);
	if (id.raw) signal_publickey_destroy(id);
	if (kpub.raw) signal_kyber_public_key_destroy(kpub);
	if (bundle.raw) signal_pre_key_bundle_destroy(bundle);
	if (addr.raw) signal_address_destroy(addr);
	if (local.raw) signal_address_destroy(local);
	return rc;
}

/* ---- messages ------------------------------------------------------------ */

int sg_encrypt(sg_ctx *c, const char *peer, const uint8_t *pt, size_t n, uint64_t now_ms, uint8_t **out, size_t *len, int *type) {
	int rc = 0;
	SignalMutPointerProtocolAddress addr = {0}, local = {0};
	SignalMutPointerCiphertextMessage msg = {0};
	SignalOwnedBuffer b = {0};
	addr = make_addr(peer, &rc);
	if (rc) goto done;
	local = make_addr("irkki-local", &rc);
	if (rc) goto done;
	stores s;
	init_stores(c, &s);
	SignalConstPointerProtocolAddress caddr = {addr.raw}, clocal = {local.raw};
	SignalConstPointerFfiSessionStoreStruct cs = {&s.session};
	SignalConstPointerFfiIdentityKeyStoreStruct ci = {&s.identity};
	CK(signal_encrypt_message(&msg, bb(pt, n), caddr, clocal, cs, ci, now_ms));
	SignalConstPointerCiphertextMessage cm = {msg.raw};
	uint8_t t = 0;
	CK(signal_ciphertext_message_type(&t, cm));
	CK(signal_ciphertext_message_serialize(&b, cm));
	*out = dup(b.base, b.length);
	*len = b.length;
	*type = t;
	if (!*out) rc = -1;
done:
	if (b.base) signal_free_buffer(b.base, b.length);
	if (msg.raw) signal_ciphertext_message_destroy(msg);
	if (addr.raw) signal_address_destroy(addr);
	if (local.raw) signal_address_destroy(local);
	return rc;
}

int sg_decrypt(sg_ctx *c, const char *peer, int type, const uint8_t *ct, size_t n, uint8_t **out, size_t *len) {
	int rc = 0;
	SignalMutPointerProtocolAddress addr = {0}, local = {0};
	SignalMutPointerSignalMessage m = {0};
	SignalMutPointerPreKeySignalMessage pm = {0};
	SignalOwnedBuffer b = {0};
	addr = make_addr(peer, &rc);
	if (rc) goto done;
	local = make_addr("irkki-local", &rc);
	if (rc) goto done;
	stores s;
	init_stores(c, &s);
	SignalConstPointerProtocolAddress caddr = {addr.raw}, clocal = {local.raw};
	SignalConstPointerFfiSessionStoreStruct cs = {&s.session};
	SignalConstPointerFfiIdentityKeyStoreStruct ci = {&s.identity};
	if (type == 3) {
		CK(signal_pre_key_signal_message_deserialize(&pm, bb(ct, n)));
		SignalConstPointerPreKeySignalMessage cpm = {pm.raw};
		SignalConstPointerFfiPreKeyStoreStruct cpk = {&s.prekey};
		SignalConstPointerFfiSignedPreKeyStoreStruct csp = {&s.signed_};
		SignalConstPointerFfiKyberPreKeyStoreStruct ck = {&s.kyber};
		CK(signal_decrypt_pre_key_message(&b, cpm, caddr, clocal, cs, ci, cpk, csp, ck));
	} else {
		CK(signal_message_deserialize(&m, bb(ct, n)));
		SignalConstPointerSignalMessage cm = {m.raw};
		CK(signal_decrypt_message(&b, cm, caddr, clocal, cs, ci));
	}
	*out = dup(b.base, b.length);
	*len = b.length;
	if (!*out) rc = -1;
done:
	if (b.base) signal_free_buffer(b.base, b.length);
	if (m.raw) signal_message_destroy(m);
	if (pm.raw) signal_pre_key_signal_message_destroy(pm);
	if (addr.raw) signal_address_destroy(addr);
	if (local.raw) signal_address_destroy(local);
	return rc;
}

/* ---- identities and sessions -------------------------------------------- */

int sg_has_session(sg_ctx *c, const char *peer) { return find(c, K_SESSION, 0, peer) != NULL; }

int sg_drop_session(sg_ctx *c, const char *peer) {
	drop(c, K_SESSION, 0, peer);
	return 0;
}

int sg_forget_identity(sg_ctx *c, const char *peer) {
	drop(c, K_IDENT, 0, peer);
	return 0;
}

int sg_peer_identity(sg_ctx *c, const char *peer, uint8_t **out, size_t *len) {
	struct ent *e = find(c, K_IDENT, 0, peer);
	if (!e) { set_msg("no identity is known for that contact"); return -1; }
	*out = dup(e->data, e->len);
	*len = e->len;
	return *out ? 0 : -1;
}

int sg_own_identity(sg_ctx *c, uint8_t **out, size_t *len) {
	int rc = 0;
	SignalMutPointerPrivateKey k = {0};
	SignalMutPointerPublicKey p = {0};
	CK(signal_privatekey_deserialize(&k, bb(c->priv, c->privlen)));
	SignalConstPointerPrivateKey ck = {k.raw};
	CK(signal_privatekey_get_public_key(&p, ck));
	rc = serialize_pub(p, out, len);
done:
	if (k.raw) signal_privatekey_destroy(k);
	if (p.raw) signal_publickey_destroy(p);
	return rc;
}

int sg_safety_number(sg_ctx *c, const char *peer, char **out) {
	int rc = 0;
	uint8_t *mine = NULL, *theirs = NULL;
	size_t mn = 0, tn = 0;
	SignalMutPointerPublicKey lk = {0}, rk = {0};
	SignalMutPointerFingerprint fp = {0};
	SignalCStringPtr s = NULL;
	if (sg_own_identity(c, &mine, &mn) || sg_peer_identity(c, peer, &theirs, &tn)) { rc = -1; goto done; }
	CK(signal_publickey_deserialize(&lk, bb(mine, mn)));
	CK(signal_publickey_deserialize(&rk, bb(theirs, tn)));
	SignalConstPointerPublicKey clk = {lk.raw}, crk = {rk.raw};
	// The keys themselves name each side, so a nick change doesn't change the number.
	CK(signal_fingerprint_new(&fp, 5200, 2, bb(mine, mn), clk, bb(theirs, tn), crk));
	SignalConstPointerFingerprint cfp = {fp.raw};
	CK(signal_fingerprint_display_string(&s, cfp));
	*out = dupstr((const char *)s);
	if (!*out) rc = -1;
done:
	if (s) signal_free_string(s);
	if (fp.raw) signal_fingerprint_destroy(fp);
	if (lk.raw) signal_publickey_destroy(lk);
	if (rk.raw) signal_publickey_destroy(rk);
	free(mine);
	free(theirs);
	return rc;
}
