var Tr = Array.isArray, rl = Array.prototype.indexOf, Nr = Array.prototype.includes, On = Array.from, es = Object.defineProperty, yt = Object.getOwnPropertyDescriptor, nl = Object.getOwnPropertyDescriptors, Ca = Object.prototype, il = Array.prototype, ts = Object.getPrototypeOf, vi = Object.isExtensible, al = Object.prototype.hasOwnProperty;
const rs = () => {
};
function sl(e) {
  for (var t = 0; t < e.length; t++)
    e[t]();
}
function ol() {
  var e, t, r = new Promise((i, a) => {
    e = i, t = a;
  });
  return { promise: r, resolve: e, reject: t };
}
const fe = 2, sr = 4, ll = 1 << 24, dt = 16, et = 32, Qe = 64, ns = 128, Tn = 256, $e = 512, be = 2048, Fe = 4096, Be = 8192, Se = 16384, Gt = 32768, Jr = 1 << 25, wr = 65536, di = 1 << 17, en = 1 << 19, xe = 1 << 28, fl = 1 << 20, Vr = 1 << 21, yr = 1 << 22, st = 1 << 23, ul = 1 << 27, ot = 1 << 26, ir = /* @__PURE__ */ Symbol("$state"), is = /* @__PURE__ */ Symbol("component"), cl = /* @__PURE__ */ Symbol("legacy props"), as = /* @__PURE__ */ Symbol("attributes"), hi = /* @__PURE__ */ Symbol("class"), _i = /* @__PURE__ */ Symbol("style"), pi = /* @__PURE__ */ Symbol("text"), bn = /* @__PURE__ */ Symbol("form reset");
const vl = 1, dl = 2, ss = 4, hl = 8, _l = 16, pl = 1, gl = 4, ml = 8, bl = 16, wl = 1, os = {}, Pe = /* @__PURE__ */ Symbol("uninitialized"), yl = "http://www.w3.org/1999/xhtml";
function kl(e) {
  console.warn("https://svelte.dev/e/derived_inert");
}
function xl(e) {
  console.warn("https://svelte.dev/e/select_multiple_invalid_value");
}
function Sl(e) {
  console.warn("https://svelte.dev/e/svelte_boundary_reset_noop");
}
function ls(e) {
  return e === this.v;
}
function Tl(e, t) {
  return e != e ? t == t : e !== t || e !== null && typeof e == "object" || typeof e == "function";
}
function fs(e) {
  return !Tl(e, this.v);
}
function Nl(e) {
  throw new Error("https://svelte.dev/e/lifecycle_outside_component");
}
function El(e) {
  throw new Error("https://svelte.dev/e/each_key_duplicate");
}
function Cl(e) {
  throw new Error("https://svelte.dev/e/effect_in_teardown");
}
function Ml(e) {
  throw new Error("https://svelte.dev/e/effect_in_unowned_derived");
}
function Al(e) {
  throw new Error("https://svelte.dev/e/effect_orphan");
}
function Il(e) {
  throw new Error("https://svelte.dev/e/effect_update_depth_exceeded");
}
function us(e) {
  throw new Error("https://svelte.dev/e/invalid_bundler_config");
}
function Dl(e) {
  throw new Error("https://svelte.dev/e/props_invalid_value");
}
function Ll(e) {
  throw new Error("https://svelte.dev/e/state_descriptors_fixed");
}
function Rl(e) {
  throw new Error("https://svelte.dev/e/state_prototype_fixed");
}
function Ol(e) {
  throw new Error("https://svelte.dev/e/state_unsafe_mutation");
}
function Pl(e) {
  throw new Error("https://svelte.dev/e/svelte_boundary_reset_onerror");
}
let kr = !1;
let Ci = !1, nr = [];
function cs() {
  var e = nr;
  nr = [], sl(e);
}
function Mi(e) {
  if (nr.length === 0 && !Ur) {
    var t = nr;
    queueMicrotask(() => {
      t === nr && cs();
    });
  }
  nr.push(e);
}
function Bl() {
  for (; nr.length > 0; )
    cs();
}
const Hl = -6145;
function Ue(e, t) {
  e.f = e.f & Hl | t;
}
function tn(e) {
  (e.f & $e) !== 0 || e.edges === null ? Ue(e, 0) : Ue(e, Fe);
}
let je = null;
function Nn(e) {
  je = e;
}
function Er(e, t = !1, r) {
  je = {
    p: je,
    i: !1,
    c: null,
    e: null,
    s: e,
    x: null,
    r: (
      /** @type {Effect} */
      ce
    ),
    l: null
  };
}
function Cr(e) {
  var t = (
    /** @type {ComponentContext} */
    je
  ), r = t.e;
  if (r !== null) {
    t.e = null;
    for (var i of r)
      Is(i);
  }
  return e !== void 0 && (t.x = e), t.i = !0, je = t.p, Ai(e);
}
function Ai(e = {}) {
  return es(e, is, { value: !0 }), e;
}
function vs() {
  return !0;
}
let ds = null;
function ql(e, t, r, i) {
  var a = t.map(Yr);
  {
    i(a);
    return;
  }
}
function zl(e) {
  for (; e.merged !== null; ) e = e.merged;
  return e;
}
// @__NO_SIDE_EFFECTS__
function Yr(e) {
  var t = fe | be;
  return ce !== null && (ce.f |= en), {
    ctx: je,
    deps: null,
    dv: null,
    edges: null,
    effects: null,
    equals: ls,
    f: t,
    fn: e,
    reactions: null,
    mv: 0,
    rv: 0,
    v: (
      /** @type {V} */
      Pe
    ),
    wv: 0,
    parent: ce,
    ac: null
  };
}
// @__NO_SIDE_EFFECTS__
function se(e) {
  const t = /* @__PURE__ */ Yr(e);
  return Ks(t), t;
}
// @__NO_SIDE_EFFECTS__
function hs(e) {
  const t = /* @__PURE__ */ Yr(e);
  return t.equals = fs, t;
}
function Kl(e) {
  var t = e.effects;
  if (t !== null) {
    e.effects = null;
    for (var r = 0; r < t.length; r += 1)
      ht(
        /** @type {Effect} */
        t[r]
      );
  }
}
function Ii(e) {
  var t = ce, r = e.parent;
  if (!Mt && r !== null && e.v !== Pe && // if it was never evaluated before, it's guaranteed to fail downstream, so we try to execute instead
  (r.f & (Se | Be)) !== 0)
    return kl(), tn(e), e.v;
  Jt(r);
  try {
    return Kl(e), Ys(e);
  } finally {
    Jt(t);
  }
}
function En(e) {
  var t = (
    /** @type {Derived} */
    e
  );
  if (zi(t)) {
    var r = Ne?.records, i = r?.get(t), a = i === void 0 ? null : Js(t);
    if (i !== void 0 && ki(i.deps, i.dv, a)) {
      if (fr(a)) return;
      r.delete(t), Zs(t, i);
    } else
      Ii(t);
  }
}
function Fl(e) {
  if (e.effects !== null)
    for (const t of e.effects)
      (t.teardown || (t.f & ul) !== 0) && (t.teardown?.(), t.fn !== null && (t.teardown = rs), Ki(t), Oi(t));
}
function _s(e) {
  if (e.effects !== null)
    for (const t of e.effects)
      t.teardown && t.fn !== null && Qr(t);
}
let or = null, _r = null, he = null, hn = null, ke = null;
function gi(e) {
  ke = e;
}
function Cn(e) {
  var t = ke = {
    reverted_values: new Map(ke?.reverted_values),
    derived_cache: null,
    parent: ke
  };
  for (const [r, i] of e ?? []) t.reverted_values.set(r, i);
  return t;
}
function Di(e, t) {
  for (var r = ke; r !== null; r = r.parent) {
    var i = r.reverted_values;
    if (t !== void 0) {
      var a = i.get(e);
      if (a === void 0 || a.v === zr(e)) continue;
      i.set(t, {
        v: t.v,
        wv: qi(),
        e: !1,
        assigned: !1
      });
    }
    i.delete(e), r.derived_cache?.clear();
  }
}
let Nt = null;
function zr(e) {
  return e.v;
}
let Ne = null, mi = null;
var Ul = /* @__PURE__ */ new Set();
let Ur = !1, jr = null, wn = null;
var Ma = 0, yn = 0;
function Li() {
  return ++yn;
}
let jl = 1, ni = null, Gl = 0;
const bi = [], Mn = [];
function Wl(e) {
  for (let t = Mn.length - 1; t >= 0; t--)
    e.wv >= Mn[t] && bi[t].push(e);
}
class Et {
  id = jl++;
  /** True as soon as `#process` was called */
  started = !1;
  linked = !0;
  /** @type {Batch | null} */
  prev = null;
  /** @type {Batch | null} */
  next = null;
  /** @type {Map<Effect, ReturnType<typeof deferred<any>>> | null} */
  async_deriveds = null;
  /**
   * The current values (and their versions) of any sources that are updated in this batch,
   * including deriveds that were overridden via assignment — until it commits them (see `#commit`).
   * Its keys are those of `this.previous`, plus the sources this batch gave their first value. `e` says whether
   * the value is an error
   * @type {Map<Value, BatchValue>}
   */
  current = /* @__PURE__ */ new Map();
  /**
   * The values (and their versions) of any sources that are updated in this batch _before_ those updates took place.
   * For a derived, `assigned` says whether its value before was assigned, too (otherwise it was computed).
   * A source that this batch gave its first value (e.g. an async expression that resolved for the first time) has
   * no entry: there's no value from before it, so other views can't undo the write, and teardowns don't revert it.
   * @type {Map<Value, BatchValue>}
   */
  previous = /* @__PURE__ */ new Map();
  /**
   * Results of reactions that belong to this batch rather than to the real world:
   * deriveds evaluated in this batch's view of the world with values that are not the
   * latest ones, and block/async effects that ran while this batch was processed.
   * Effect records become global state when the batch commits (see `promote_record`)
   * @type {Map<Reaction, BatchRecord> | null}
   */
  records = null;
  /**
   * Earlier batches whose changes are part of this batch's view of the world, because
   * they intersect with it (this batch will be merged into them, see `#merge`)
   * @type {Batch[]}
   */
  folded = [];
  /**
   * When the batch is committed (and the DOM is updated), we need to remove old branches
   * and append new ones by calling the functions added inside (if/each/key/etc) blocks.
   * Each callback maps to the writes that apply in the teardowns it causes, if it was added
   * while block effects re-ran eagerly (see `eager_block_writes`)
   * @type {Map<(batch: Batch) => void, Map<Value, BatchValue> | null> | null}
   */
  #r = null;
  /**
   * If a fork is discarded, we need to destroy any effects that are no longer needed
   * (see `#commit_callbacks`)
   * @type {Map<(batch: Batch) => void, Map<Value, BatchValue> | null> | null}
   */
  #l = null;
  /**
   * Async effects that are currently in flight
   * @type {Map<Effect, number> | null}
   */
  #e = null;
  /**
   * Effects whose async work settled, waiting to be removed from `#pending`
   * when this batch starts processing (so another batch flushing first doesn't
   * treat this batch's boundary work as rendered before it flushes)
   * @type {Effect[]}
   */
  #n = [];
  /**
   * A deferred that resolves when the batch is committed, used with `settled()`
   * TODO replace with Promise.withResolvers once supported widely enough
   * @type {{ promise: Promise<void>, resolve: (value?: any) => void, reject: (reason: unknown) => void } | null}
   */
  #i = null;
  /**
   * Effects to (re-)validate when this batch is processed next, and their status (DIRTY or MAYBE_DIRTY):
   * those that were scheduled while it wasn't being processed (see {@link schedule}), and those whose run
   * was deferred because it has pending work (see `#defer_effects`)
   * @type {Map<Effect, number> | null}
   */
  #a = null;
  /**
   * Effects that were scheduled in this batch but not yet 'resolved' into the
   * root effects that need to be flushed. Resolving — the upwards traversal that
   * stamps ancestor branches/roots with the pass's `traversal_version` (see `#resolve`) —
   * is deferred until the batch is processed.
   * May contain duplicates — deduplication happens during resolving
   * @type {Effect[]}
   */
  #t = [];
  /**
   * Branches that still exist, but will be destroyed when this batch
   * is committed — we skip over these during `#process`
   * @type {Set<Effect> | null}
   */
  #s = null;
  /**
   * Branches that this batch selected (see `unskip_effect`). A branch that is offscreen until
   * it is committed (see `EFFECT_OFFSCREEN`) only exists in the views of the batches that selected it
   * @type {Set<Effect> | null}
   */
  #o = null;
  is_fork = !1;
  /**
   * The batch that this one was merged into, if any (see `#merge`). Its async work that is still in flight
   * continues as part of that one
   * @type {Batch | null}
   */
  merged = null;
  /**
   * Batches whose runs this batch aborted. Merge into them before waiting for pending work.
   * Requests belong to this batch because a synchronous derived can abort outside traversal,
   * before an unrelated batch is processed (e.g. a fork being committed).
   * @type {Set<Batch> | null}
   */
  merge_requests = null;
  #T = !1;
  #u = !1;
  constructor() {
    _r === null ? or = _r = this : (_r.next = this, this.prev = _r), _r = this;
  }
  #b() {
    return !1;
  }
  /**
   * Whether `effect` is a branch that this batch skips, that only exists offscreen for other batches,
   * or that a batch whose writes are part of this batch's view skips (unless this batch selected it)
   * @param {Effect} effect
   */
  #c(t) {
    if (this.#s?.has(t)) return !0;
    if (this.#o?.has(t)) return !1;
    if ((t.f & xe) !== 0) return !0;
    for (var r = this.folded.length - 1; r >= 0; r--) {
      var i = this.folded[r];
      if (i.#s?.has(t)) return !0;
      if (i.#o?.has(t)) return !1;
    }
    return !1;
  }
  /**
   * Whether `effect` is inside a branch that this batch skips, i.e. doesn't exist in its view of the world
   * @param {Effect} effect
   */
  is_skipped(t) {
    for (var r = (
      /** @type {Effect | null} */
      t
    ); r !== null; r = r.parent)
      if (this.#c(r)) return !0;
    return !1;
  }
  /**
   * Whether async work in `effect` holds up this batch — or, with `root`, the boundary whose content `root` is.
   * It doesn't if the effect is inside a branch that this batch skips (the branch is going to be destroyed),
   * or inside a boundary that is pending (which shows its pending snippet in the meantime).
   * Unlike a skipped branch, the content of a pending boundary does exist in the view of the batch: its
   * effects are still re-validated (see `#revalidate`), they just don't keep the batch from committing
   * @param {Effect} effect
   * @param {Effect | null} [root]
   */
  is_blocked_by(t, r = null) {
    return !1;
  }
  /**
   * Whether `root` (a boundary's `#main_effect`) exists and has no blocking pending async work in this batch's view
   * @param {Effect} root
   */
  is_boundary_ready(t) {
    return !0;
  }
  /**
   * @param {Effect} effect
   */
  skip_effect(t) {
    (this.#s ??= /* @__PURE__ */ new Set()).add(t), this.#o?.delete(t);
  }
  /**
   * @param {Effect} effect
   */
  unskip_effect(t) {
    (this.#s?.delete(t) || !this.#o?.has(t) && ((t.f & xe) !== 0 || kr)) && this.revalidate_branch(t), (this.#o ??= /* @__PURE__ */ new Set()).add(t);
  }
  /**
   * Sync mode only (remove once non-async mode is removed)
   */
  get has_skipped_branches() {
    return this.#s !== null && this.#s.size > 0;
  }
  /**
   * Like `unskip_effect`, for a branch that was just created offscreen while this batch is processed.
   * Its effects ran in this batch's view of the world when they were created, so there's nothing to re-validate
   * TODO can we skip revalidation in `unskip_effect` in more cases, by detecting whether things changed
   * inside a branch while it was skipped?
   * @param {Effect} effect
   */
  unskip_new_effect(t) {
    (this.#o ??= /* @__PURE__ */ new Set()).add(t);
  }
  /**
   * @param {Effect} effect
   */
  revalidate_branch(t) {
    for (var r = t.first; r !== null; r = r.next) {
      var i = r.f;
      (i & (Se | Be)) === 0 && !this.#c(r) && ((i & (et | Qe | di)) === 0 && r.fn !== null && this.schedule(r, Fe), this.revalidate_branch(r));
    }
  }
  /**
   * Convert the effects that were scheduled in this batch into the root effects
   * that need to be traversed, stamping the path to each effect with `version`
   * (in `wv` on ancestor branches/roots) so that the traversal can find them.
   * Because stamps are scoped to a single traversal pass, skipped, detached,
   * inert, or erroring branches can never leak markers to later passes.
   * @param {number} version
   * @returns {Effect[]}
   */
  #h(t) {
    var r = [];
    for (const o of this.#t)
      if (!((o.f & (Se | Be)) !== 0 || (o.f & (be | Fe)) === 0)) {
        for (var i = o, a = !1; i.parent !== null; ) {
          i = i.parent;
          var s = i.f;
          if ((s & (Qe | et)) !== 0) {
            if (i.wv === t) {
              a = !0;
              break;
            }
            i.wv = t;
          }
        }
        a || r.push(i);
      }
    return this.#t = [], r;
  }
  #v() {
    for (var t = this; t !== null; )
      t = t.#w();
  }
  /**
   * Processes this batch and returns the batch that needs to be processed next, if any
   * @returns {Batch | null}
   */
  #w() {
    if (he = hn = this, this.#e !== null && this.#n.length > 0) {
      for (const S of this.#n) {
        var t = this.#e.get(S) ?? 0;
        t <= 1 ? this.#e.delete(S) : this.#e.set(S, t - 1);
      }
      this.#n.length = 0;
    }
    if (ke?.derived_cache?.clear(), this.started = !0, ni = this.id, this.#a !== null) {
      for (const [S, E] of this.#a) this.#m(S, E);
      this.#a.clear();
    }
    this.activate();
    for (var r = jr = [], i = [], a = wn = []; this.#t.length > 0; ) {
      Ma++ > 1e3 && (this.#d(), Xl());
      var s = ++Gl, o = this.#h(s);
      bi.push(o), Mn.push(s);
      try {
        for (let S = 0; S < o.length; S++) {
          var f = o[S];
          (f.f & Se) === 0 && this.#p(f, r, i, s);
        }
      } catch (S) {
        const E = this.#b();
        if (E)
          this.#f(i), this.#f(r), this.#f(this.#t), this.#f(a);
        else {
          for (const T of this.#t)
            Ue(T, 0);
          for (const T of a)
            Ue(T, 0);
        }
        this.#t = [];
        for (const T of o)
          ps(T);
        throw E || this.discard(), S;
      } finally {
        bi.pop(), Mn.pop();
      }
      if (this.#t.length > 0) {
        for (const S of i) this.#t.push(S);
        for (const S of r) this.#t.push(S);
        i.length = 0, r.length = 0;
      }
    }
    if (he = null, a.length > 0) {
      var v = Et.ensure();
      for (const S of a)
        (S.f & (be | Fe)) !== 0 && v.schedule(S, Fe);
    }
    if (jr = null, wn = null, this.merge_requests !== null && this.merge_requests.size > 0) {
      const S = Array.from(this.merge_requests, zl).filter((E) => E !== this && E.linked && !E.is_fork).sort((E, T) => E.id - T.id);
      if (this.merge_requests.clear(), S.length > 0) {
        this.#f(i), this.#f(r);
        for (var _ = this, c = S.length; c--; ) {
          var d = S[c];
          d !== _ && (d.#k(_), _ = d);
        }
        return _;
      }
    }
    const m = this.#y();
    if (m)
      return this.#f(i), this.#f(r), m.#k(this), m;
    this.#S(!0), this.#x(this.#r);
    var w = _n, k = gr;
    try {
      _n = !0;
      var D = Aa(i);
      Aa(r, D);
    } finally {
      _n = w, gr = k;
    }
    this.#i?.resolve();
    var p = (
      /** @type {Batch | null} */
      /** @type {unknown} */
      he
    );
    if (!this.#e?.size && (this.#t.length === 0 || p !== null) && this.#d(), p !== null && ke !== null)
      for (const [S, E] of ke.reverted_values)
        p.previous.get(S)?.wv !== E.wv && ke.reverted_values.delete(S);
    return p;
  }
  /**
   * Schedule the reactions that (transitively) depend on `sources` for re-validation in this batch.
   * They are marked MAYBE_DIRTY, which means that they are only re-run if the exact versions
   * of their dependencies differ from the ones they last saw (in this batch's view of the world)
   * @param {Iterable<Source>} sources
   */
  #_(t) {
  }
  /**
   * Traverse the effect tree, executing effects or stashing
   * them for later execution as appropriate
   * @param {Effect} root
   * @param {Effect[]} effects
   * @param {Effect[]} render_effects
   * @param {number} version
   */
  #p(t, r, i, a) {
    t.wv = a - 1;
    for (var s = t.first; s !== null; ) {
      var o = s.f, f = (o & (et | Qe)) !== 0, v = f && s.wv < a, _ = v || (o & (Be | di)) !== 0 || this.#c(s);
      if (!_ && s.fn !== null) {
        f ? (o & Qe) !== 0 && (s.wv = a - 1) : (o & sr) !== 0 ? r.push(s) : (o & fl) !== 0 ? i.push(s) : zi(s) && Qr(s);
        var c = s.first;
        if (c !== null) {
          s = c;
          continue;
        }
      }
      for (; s !== null; ) {
        var d = s.next;
        if (d !== null) {
          s = d;
          break;
        }
        s = s.parent;
      }
    }
  }
  #y() {
    for (var t = this.prev; t !== null; t = t.prev)
      if (!t.is_fork && this.#N(t)) return t;
    return null;
  }
  /** @param {Batch} batch */
  #N(t) {
    for (const r of this.current.keys())
      if (t.current.has(r)) return !0;
    return !1;
  }
  /**
   * Take over the writes of a later batch that depends on this one, because it finished first
   * or aborted one of this batch's runs.
   * Values it produced (async results, deriveds) remain valid; block effects select their
   * branches again for this batch, if needed (their selections are keyed by batch)
   * @param {Batch} batch
   */
  #k(t) {
    if (t.merge_requests !== null) {
      for (const i of t.merge_requests) (this.merge_requests ??= /* @__PURE__ */ new Set()).add(i);
      t.merge_requests.clear();
    }
    for (const [i, a] of t.current) {
      if (!this.previous.has(i)) {
        const s = t.previous.get(i);
        s && this.previous.set(i, s);
      }
      this.current.set(i, a);
    }
    for (const [i, a] of t.records ?? [])
      (i.f & dt) === 0 && (this.records?.get(i), (this.records ??= /* @__PURE__ */ new Map()).set(i, a), t.records?.delete(i));
    if (t.#n.length > 0) {
      for (const i of t.#n)
        this.#n.push(i);
      t.#n.length = 0;
    }
    if (t.#a !== null) {
      for (const [i, a] of t.#a)
        this.#g(i, a);
      t.#a.clear();
    }
    const r = () => t.discard();
    this.oncommit(r), this.ondiscard(r), t.merged = this, t.#d();
  }
  /**
   * Note that `effect` needs to be (re-)validated, without downgrading a DIRTY effect to MAYBE_DIRTY
   * @param {Effect} effect
   * @param {number} status DIRTY or MAYBE_DIRTY
   */
  #g(t, r) {
    (r === be || this.#a?.get(t) !== be) && (this.#a ??= /* @__PURE__ */ new Map()).set(t, r);
  }
  /**
   * @param {Effect[]} effects
   */
  #f(t) {
    for (var r = 0; r < t.length; r += 1) {
      var i = t[r], a = i.f & (be | Fe);
      a !== 0 && (this.#g(i, i.dv === null ? Fe : a), Ue(i, 0));
    }
  }
  /**
   * Associate a change to a given source with the current
   * batch, noting its previous and current values (and versions).
   * The source itself is only updated if this is its latest value, i.e. unless this
   * is a fork (whose writes only exist in its own view of the world) or a later batch
   * already wrote to it (e.g. because an async expression resolved in an earlier batch).
   * @param {Value} source
   * @param {any} value
   * @param {boolean} same whether the value equals the real one (it can, if this batch sees another one, see
   * `internal_set`) — in which case the source isn't updated, and the value gets the same version
   * @param {boolean} [error] whether the value is an error (thrown when read, see `runtime.js#get`)
   * @param {Effect[] | null} [updated_during_traversal]
   */
  capture(t, r, i, a = !1, s = null) {
    var o = this.previous.get(t), f = Ql(this, t);
    o === void 0 && (o = f?.previous.get(t), o === void 0 && (t.v !== Pe || (t.f & (fe | yr)) === 0) && (o = {
      v: t.v,
      wv: t.wv,
      e: (t.f & st) !== 0,
      assigned: (t.f & ot) !== 0
    }), o !== void 0 && this.previous.set(t, o)), Mt ? Di(t) : o !== void 0 && (ke?.reverted_values.set(t, o), ke?.derived_cache?.clear());
    var v = {
      v: r,
      wv: i ? t.wv : qi(),
      e: a,
      // a write to a derived is an assignment
      assigned: (t.f & fe) !== 0,
      async: (t.f & yr) !== 0
    };
    this.current.set(t, v), _n && (gr ??= /* @__PURE__ */ new Set()).add(t), i && Hi(), !this.is_fork && f !== null && f.previous.set(t, v), !this.is_fork && !i && f === null && $l(t, v), i || (yn++, this.mark(t, be, s));
  }
  deactivate() {
    he = hn = Ne = null;
  }
  flush() {
    var t = Cn(this.previous);
    try {
      this.#v(), kr && Ul.size > 0;
    } finally {
      Ma = 0, mi = null, jr = null, wn = null, ke = t.parent, this.deactivate();
    }
  }
  discard() {
    this.#x(this.#l), this.#d(), this.#i?.resolve();
  }
  #E() {
  }
  /**
   * Make this batch's writes the real world, part of every other batch's view (see `#commit`).
   * If it has pending work it stays linked, coming first from now on (see `#move_to_front`)
   */
  commit_writes() {
  }
  /**
   * @param {Effect} effect
   */
  increment(t) {
  }
  /**
   * @param {Effect} effect
   */
  decrement(t) {
  }
  /** @param {(batch: Batch) => void} fn */
  oncommit(t) {
    (this.#r ??= /* @__PURE__ */ new Map()).set(
      t,
      Ft?.size ? Ft : null
    );
  }
  /** @param {(batch: Batch) => void} fn */
  ondiscard(t) {
    (this.#l ??= /* @__PURE__ */ new Map()).set(
      t,
      Ft?.size ? Ft : null
    );
  }
  /**
   * Runs the commit/discard callbacks.
   * A callback that was added while block effects re-ran eagerly detaches the branches that such a run
   * deselected (see `flush_queued_effects`). The teardowns it causes see the writes that applied in the
   * run's view, like they would have during the run: of the values that the current teardown context
   * reverts, the writes of the effects that ran before the one whose writes caused the run are restored.
   * Callbacks run untracked, because a batch can commit while an effect runs (e.g. one that calls `flushSync`)
   * @param {Map<(batch: Batch) => void, Map<Value, BatchValue> | null> | null} callbacks
   */
  #x(t) {
    t === null || t.size === 0 || (Mr(() => {
      for (const [i, a] of t) {
        if (a === null) {
          i(this);
          continue;
        }
        var r = Cn();
        for (const [s, o] of a)
          r.reverted_values.has(s) && r.reverted_values.set(s, o);
        try {
          i(this);
        } finally {
          ke = r.parent;
        }
      }
    }), t.clear());
  }
  settled() {
    return (this.#i ??= ol()).promise;
  }
  static ensure() {
    if (he === null) {
      const t = he = new Et();
      hn === null && !Ur && Mi(() => {
        t.started || t.flush();
      });
    }
    return he;
  }
  /**
   * Make this the current batch, and its view of the world the active one
   */
  activate() {
    he = this, Ne = this, ni !== this.id && (ni = null);
  }
  /**
   * Run in this batch's view without changing the caller's read context.
   * The current batch is left intact, just as with `ensure()` — writes and newly
   * created effects still need to be flushed after returning to the caller.
   * @template T
   * @param {() => T} fn
   * @returns {T}
   */
  with_view(t) {
    return Ne === this ? t() : tf(() => (this.activate(), t()));
  }
  /**
   * The record of `reaction` in this batch's view of the world, i.e. that of this batch
   * or of the (earlier) batches whose changes it includes, if any
   * @param {Reaction} reaction
   * @returns {BatchRecord | undefined}
   */
  get_record(t) {
    var r = this.records?.get(t);
    return r;
  }
  /**
   * @param {Value} signal
   * @param {number} status should be DIRTY or MAYBE_DIRTY
   * @param {Effect[] | null} [updated_during_traversal]
   * @returns {void}
   */
  mark(t, r, i = null) {
    var a = t.reactions;
    if (a !== null)
      for (var s = a.length, o = 0; o < s; o++) {
        var f = a[o], v = f.f, _ = (v & be) === 0;
        if ((v & fe) !== 0) {
          _ && Ue(f, r);
          var c = (
            /** @type {Derived} */
            f
          );
          c.mv !== yn && (c.mv = yn, this.mark(c, Fe, i));
        } else if (_) {
          var d = (
            /** @type {Effect} */
            f
          );
          (v & dt) !== 0 && Lt !== null && (Ue(d, r), Lt.add(d)), i !== null ? (Ue(d, r), i.push(d)) : this.schedule(d, r);
        }
      }
  }
  /**
   * Schedule `effect` to be (re-)validated when this batch is processed.
   * @param {Effect} effect
   * @param {number} status DIRTY or MAYBE_DIRTY
   */
  schedule(t, r) {
    if (mi = t, hn === this || !this.started && !this.is_fork && t === oe) {
      this.#m(t, r);
      return;
    }
    if (!this.started && !this.is_fork && this.prev === null && this.next === null && Ne === null) {
      this.#m(t, r);
      return;
    }
    (t.f & Vr) === 0 && (r = Fe), this.#g(t, r);
  }
  /**
   * @param {Effect} effect
   * @param {number} status
   */
  #m(t, r) {
    (t.f & be) === 0 && Ue(t, r), this.#t.push(t);
  }
  /** @param {boolean} commit whether the effects' runs become global state */
  #S(t = !1) {
    var r = this.records;
    if (r !== null) {
      this.records = null;
      for (const [a, s] of r)
        if ((a.f & (fe | Se)) === 0) {
          var i = !1;
          t && !i && Zs(a, s), Pf(a);
        }
    }
  }
  /**
   * A batch that committed while work inside a pending boundary was in flight stays linked, so that the results
   * arrive in it. Its writes are the real world now, part of every other batch's view, so it comes first from now
   * on: This ensures logic about who sees what values in intersects/merge/etc work correctly.
   */
  #C() {
  }
  #d() {
    if (this.linked) {
      var t = this.prev, r = this.next;
      t === null ? or = r : t.next = r, r === null ? _r = t : r.prev = t, this.linked = !1, this.#S();
    }
  }
}
let Jl = null;
function Vl(e) {
  return Yl(e);
}
function Yl(e) {
  var t = Ur, r = Ne !== he ? Ne : null;
  Ur = !0;
  try {
    for (var i; ; ) {
      if (Bl(), he === null)
        return (
          /** @type {T} */
          i
        );
      he.flush();
    }
  } finally {
    Ur = t, Ne = r;
  }
}
function Xl() {
  try {
    Il();
  } catch (e) {
    Hn(e, mi);
  }
}
var _n = !1, gr = null;
let Lt = null, Ft = null;
function Zl(e) {
  if ((e.f & (sr | Gt)) !== sr) return !1;
  for (var t = e.b; t !== null; t = t.parent)
    if (t.is_pending)
      return t.defer_effect(e), !0;
  return !1;
}
function Aa(e, t = null) {
  var r = e.length;
  if (r === 0) return t;
  for (var i = 0; i < r; ) {
    var a = e[i++];
    if ((a.f & (Se | Be)) === 0 && // don't run if already marked for destruction in the next batch
    // (this can happen if an effect writes a value which e.g. makes an if block falsy)
    !he?.is_skipped(a) && !Zl(a) && zi(a)) {
      Lt = /* @__PURE__ */ new Set();
      var s = Xr;
      if (Qr(a), a.edges === null && a.first === null && a.nodes === null && a.teardown === null && a.ac === null && zn(a), Lt?.size > 0) {
        var o = ke;
        t !== null && Cn(t);
        var f = Ft;
        Ft = new Map(t);
        try {
          for (const _ of Lt) {
            if ((_.f & (Se | Be)) !== 0 || he?.is_skipped(_)) continue;
            const c = [_];
            let d = _.parent;
            for (; d !== null; )
              Lt.has(d) && (Lt.delete(d), c.push(d)), d = d.parent;
            for (let m = c.length - 1; m >= 0; m--) {
              const w = c[m];
              (w.f & (Se | Be)) !== 0 || he?.is_skipped(w) || Qr(w);
            }
          }
        } finally {
          Ft = f, Lt?.clear(), ke = o;
        }
      }
      if (Xr !== s && he !== null && gr !== null)
        for (const _ of gr) {
          var v = he.current.get(_);
          v !== void 0 && v.wv > s && (t ??= /* @__PURE__ */ new Map()).set(_, v);
        }
    }
    gr?.clear();
  }
  return Lt = null, t;
}
function Ql(e, t) {
  for (var r = e.next; r !== null && (r.is_fork || !r.current.has(t)); )
    r = r.next;
  return r;
}
function $l(e, t) {
  Hi(), e.v = t.v, e.wv = t.wv, e.f = t.e ? e.f | st : e.f & ~st, (e.f & fe) !== 0 && (e.f |= ot, tn(
    /** @type {Derived} */
    e
  ));
}
let ef = !1;
function tf(e) {
  var t = Ne;
  Ne = null;
  try {
    return e();
  } finally {
    Ne = t;
  }
}
function ps(e, t) {
  Ue(e, 0);
  for (var r = e.first; r !== null; )
    ps(r), r = r.next;
}
function An(e, t) {
  var r = {
    f: 0,
    v: e,
    reactions: null,
    equals: ls,
    rv: 0,
    wv: 0
  };
  return r;
}
// @__NO_SIDE_EFFECTS__
function Y(e, t) {
  const r = An(e);
  return Ks(r), r;
}
// @__NO_SIDE_EFFECTS__
function rf(e, t = !1, r = !0) {
  const i = An(e);
  return t || (i.equals = fs), i;
}
function kn(e) {
  if (oe !== null) {
    var t = oe.f;
    ((t & di) !== 0 || !St && (t & (fe | dt | yr)) !== 0) && vs() && (Tt === null || !Tt.has(e)) && Ol();
  }
}
function g(e, t, r = !1) {
  return kn(e), zt(e, t, r);
}
function zt(e, t, r = !1) {
  let i = r ? xt(t) : t;
  return wi(e, i, wn);
}
function wi(e, t, r = null) {
  var i = e.equals(t) && (e.f & st) === 0, a = Nt?.get(e);
  if (!i || a !== void 0) {
    var s = Et.ensure();
    (e.f & (fe | be | ot)) === (fe | be) && Ii(
      /** @type {Derived} */
      e
    ), s.capture(e, t, i, !1, r), ce !== null && (ce.f & (be | Fe | et | Qe)) === 0 && Mf(e);
  } else Mt && Di(e);
  return t;
}
function Ia(e) {
  zt(e, e.v + 1);
}
function Da(e) {
  var t = Mt && e.wv <= Kn ? ke?.reverted_values.get(e) : void 0;
  return (t ?? Nt?.get(e) ?? e).v;
}
function xt(e) {
  if (typeof e != "object" || e === null || ir in e || is in e)
    return e;
  const t = ts(e);
  if (t !== Ca && t !== il)
    return e;
  var r = /* @__PURE__ */ new Map(), i = Tr(e), a = /* @__PURE__ */ Y(0), s = ar, o = (_) => {
    if (ar === s)
      return _();
    var c = oe, d = ar;
    Ct(null), Oa(s);
    var m = _();
    return Ct(c), Oa(d), m;
  }, f = (
    /** @type {any} */
    e
  );
  i && r.set("length", /* @__PURE__ */ Y(
    /** @type {any[]} */
    e.length
  ));
  var v = (_, c) => o(() => {
    var d = c?.writable ? c.value : Pe, m = /* @__PURE__ */ Y(d);
    try {
      m.v = xt(d);
    } catch {
    }
    return m;
  });
  return new Proxy(f, {
    defineProperty(_, c, d) {
      (!("value" in d) || d.configurable === !1 || d.enumerable === !1 || d.writable === !1) && Ll(), kn(a);
      var m = r.get(c);
      return m === void 0 ? o(() => {
        var w = /* @__PURE__ */ Y(d.value);
        return r.set(c, w), w;
      }) : zt(m, d.value, !0), !0;
    },
    deleteProperty(_, c) {
      kn(a);
      var d = r.get(c);
      if (d === void 0) {
        var m = yt(_, c);
        if (m === void 0) return !0;
        d = v(c, m), r.set(c, d);
      } else if (zr(d) === Pe)
        return Mt && Di(d, a), !0;
      return zt(d, Pe), Ia(a), !0;
    },
    get(_, c, d) {
      if (c === ir)
        return e;
      var m = r.get(c);
      if (m === void 0) {
        var w = c in _, k = w ? yt(_, c) : void 0;
        (!w || k?.writable || !k && oe !== null) && (m = o(() => {
          var p = k ? xt(_[c]) : Pe, S = /* @__PURE__ */ Y(p);
          return S;
        }), r.set(c, m));
      }
      if (m !== void 0) {
        var D = n(m);
        return D !== Pe ? D : Reflect.get(
          t,
          c,
          d
        );
      }
      return Reflect.get(_, c, d);
    },
    getOwnPropertyDescriptor(_, c) {
      this.has?.(_, c);
      var d = Reflect.getOwnPropertyDescriptor(_, c), m = r.get(c);
      if (m === void 0 && d === void 0 && oe !== null && (m = v(c, d), r.set(c, m)), m !== void 0) {
        var w = n(m);
        if (w === Pe)
          return;
        if (d && "value" in d)
          d.value = w;
        else
          return {
            enumerable: !0,
            configurable: !0,
            value: w,
            writable: !0
          };
      }
      return d;
    },
    has(_, c) {
      if (c === ir)
        return !0;
      var d = r.get(c), m = d === void 0 && Reflect.has(_, c);
      if (d !== void 0 || (ce !== null || oe !== null) && (!m || yt(_, c)?.writable)) {
        d === void 0 && (d = o(() => {
          var k = m ? xt(_[c]) : Pe, D = /* @__PURE__ */ Y(k);
          return D;
        }), r.set(c, d));
        var w = n(d);
        return w !== Pe || c in t;
      }
      return m;
    },
    set(_, c, d, m) {
      kn(a);
      var w = r.get(c), k = yt(_, c), D = w === void 0 ? k !== void 0 : zr(w) !== Pe;
      if (!D && k === void 0 && c in _) {
        var p = yt(t, c) ?? yt(Ca, c);
        if (!p?.writable || !vi(_)) return !0;
      }
      if (i && c === "length")
        for (var S = d; S < zr(
          /** @type {Source<number>} */
          w
        ); S += 1) {
          var E = r.get(S + "");
          E === void 0 && S in _ && (E = v(S + "", yt(_, S)), r.set(S + "", E)), E !== void 0 && zt(E, Pe);
        }
      if (w === void 0)
        (!D || k?.writable) && (w = v(c, k), zt(w, xt(d)), r.set(c, w));
      else {
        var T = o(() => xt(d));
        zt(w, T);
      }
      if (k?.set && k.set.call(m, d), !D) {
        if (i && typeof c == "string") {
          var X = (
            /** @type {Source<number>} */
            r.get("length")
          ), Z = Number(c);
          Number.isInteger(Z) && Z >= zr(X) && zt(X, Z + 1);
        }
        Ia(a);
      }
      return !0;
    },
    ownKeys(_) {
      n(a);
      var c = Reflect.ownKeys(_).filter((w) => {
        var k = r.get(w);
        return k === void 0 || Da(k) !== Pe;
      });
      for (var [d, m] of r)
        Da(m) !== Pe && !al.call(_, d) && c.push(d);
      return c;
    },
    setPrototypeOf() {
      Rl();
    }
  });
}
function yi(e) {
  try {
    if (e !== null && typeof e == "object" && ir in e)
      return e[ir];
  } catch {
  }
  return e;
}
function gs(e, t) {
  return Object.is(yi(e), yi(t));
}
var Rt, ms = us, bs = us;
function nf() {
  if (Rt === void 0) {
    Rt = window;
    var e = Element.prototype, t = Node.prototype, r = Text.prototype;
    ms = yt(t, "firstChild").get, bs = yt(t, "nextSibling").get, vi(e) && (e[hi] = void 0, e[as] = null, e[_i] = void 0, e.__e = void 0), vi(r) && (r[pi] = void 0);
  }
}
function af(e) {
  return document.createTextNode(e);
}
function xr() {
  return document.createTextNode("");
}
// @__NO_SIDE_EFFECTS__
function lr(e) {
  return (
    /** @type {TemplateNode | null} */
    ms.call(e)
  );
}
// @__NO_SIDE_EFFECTS__
function rn(e) {
  return (
    /** @type {TemplateNode | null} */
    bs.call(e)
  );
}
function G(e, t) {
  return /* @__PURE__ */ lr(e);
}
function ye(e, t = !1) {
  {
    var r = /* @__PURE__ */ lr(e);
    return ff(r) && Ns(r) === "" ? /* @__PURE__ */ rn(r) : r;
  }
}
function J(e, t = !1) {
  return /* @__PURE__ */ lr(e);
}
function b(e, t = 1, r = !1) {
  let i = e;
  for (; t--; )
    i = /** @type {TemplateNode} */
    /* @__PURE__ */ rn(i);
  return i;
}
function sf(e) {
  e.textContent = "";
}
function ws() {
  if (Ft === null) return !1;
  var e = (
    /** @type {Effect} */
    ce.f
  );
  return (e & Gt) !== 0;
}
function of(e, t, r) {
  return (
    /** @type {T extends keyof HTMLElementTagNameMap ? HTMLElementTagNameMap[T] : Element} */
    r ? document.createElement(e, { is: r }) : document.createElement(e)
  );
}
function In() {
  return document.createDocumentFragment();
}
function lf(e = "") {
  return document.createComment(e);
}
function ys(e, t, r = "") {
  if (t.startsWith("xlink:")) {
    e.setAttributeNS("http://www.w3.org/1999/xlink", t, r);
    return;
  }
  return e.setAttribute(t, r);
}
function ff(e) {
  return e instanceof Comment;
}
function ks(e) {
  return e.nodeName;
}
function xs(e) {
  return (
    /** @type {TemplateNode | null} */
    e.lastChild
  );
}
function Ss(e) {
  return (
    /** @type {TemplateNode | null} */
    e.parentNode
  );
}
function Wt(e, t) {
  return e.appendChild(t);
}
function Pn(e, t) {
  e.before(t);
}
function Ts(e) {
  e.remove();
}
function uf(e, t) {
  return (
    /** @type {ChildNode} */
    e.removeChild(t)
  );
}
function cf(e, t) {
  e.nodeValue = t;
}
function Ns(e) {
  return e.nodeValue;
}
function vf(e, t) {
  e.value = t ?? "";
}
function df(e, t) {
  e.checked = t;
}
function hf(e, t) {
  return e.getAttribute(t);
}
function Bn(e, t) {
  e.removeAttribute(t);
}
function _f(e, t) {
  return e.hasAttribute(t);
}
function pf(e, t) {
  e.innerHTML = t;
}
function Es(e, t) {
  return document.importNode(e, t);
}
function Cs(e, t, r, i) {
  e.addEventListener(t, r, i);
}
function gf(e, t, r, i) {
  e.removeEventListener(t, r, i);
}
function mf(e, t, r, i) {
  e.style.setProperty(t, r, i);
}
function bf(e, t) {
  e.style.removeProperty(t);
}
function wf(e, t) {
  e.style.cssText = t;
}
function yf(e) {
  var t = ce;
  if (t === null)
    return e;
  if ((t.f & Gt) === 0 && (t.f & sr) === 0)
    throw e;
  Hn(e, t);
}
function Hn(e, t) {
  if (e === os)
    throw e;
  if (!(t !== null && (t.f & Se) !== 0)) {
    for (; t !== null; ) {
      if ((t.f & ns) !== 0 && (t.f & (Se | Jr)) === 0) {
        if ((t.f & Gt) === 0)
          throw e;
        try {
          t.b.error(e);
          return;
        } catch (r) {
          e = r;
        }
      }
      t = t.parent;
    }
    throw e;
  }
}
function kf(e) {
  ce === null && (oe === null && Al(), Ml()), Mt && Cl();
}
function xf(e, t) {
  var r = t.last;
  r === null ? t.last = t.first = e : (r.next = e, e.prev = r, t.last = e);
}
function Vt(e, t) {
  var r = ce;
  r !== null && (r.f & Be) !== 0 && (e |= Be);
  var i = {
    ctx: je,
    deps: null,
    dv: null,
    edges: null,
    nodes: null,
    f: e | be | $e,
    first: null,
    fn: t,
    last: null,
    next: null,
    parent: r,
    b: r && r.b,
    prev: null,
    teardown: null,
    wv: 0,
    ac: null,
    r: ds
  }, a = i;
  if ((e & sr) !== 0)
    jr !== null ? jr.push(i) : Et.ensure().schedule(i, be);
  else if (t !== null) {
    try {
      Qr(i);
    } catch (o) {
      throw ht(i), o;
    }
    a.edges === null && a.teardown === null && a.nodes === null && a.first === a.last && // either `null`, or a singular child
    (a.f & en) === 0 && (a = a.first, (e & dt) !== 0 && (e & wr) !== 0 && a !== null && (a.f |= wr));
  }
  if (a !== null && (a.parent = r, r !== null && xf(a, r), oe !== null && (oe.f & fe) !== 0 && (e & Qe) === 0)) {
    var s = (
      /** @type {Derived} */
      oe
    );
    (s.effects ??= []).push(a);
  }
  return i;
}
function Sf() {
  return oe !== null && !St;
}
function Ms(e) {
  const t = Vt(0, null);
  return Ue(t, 0), t.teardown = e, t;
}
function As(e) {
  kf();
  var t = (
    /** @type {Effect} */
    ce.f
  ), r = !oe && (t & et) !== 0 && je !== null && !je.i;
  if (r) {
    var i = (
      /** @type {ComponentContext} */
      je
    );
    (i.e ??= []).push(e);
  } else
    return Is(e);
}
function Is(e) {
  return Vt(sr, e);
}
function Tf(e) {
  Et.ensure();
  const t = Vt(Qe | en, e);
  return (r = {}) => new Promise((i) => {
    r.outro ? Sr(t, () => {
      ht(t), i(void 0);
    }) : (ht(t), i(void 0));
  });
}
function Ds(e) {
  return Vt(sr, e);
}
function Ri(e, t = 0) {
  return Vt(t, e);
}
function P(e, t = [], r = [], i = []) {
  ql(i, t, r, (a) => {
    Vt(0, () => {
      e(...a.map(n));
    });
  });
}
function qn(e, t = 0) {
  var r = Vt(dt | t, e);
  return r;
}
function Ut(e) {
  return Vt(et | en, e);
}
function Ls(e) {
  var t = e.teardown;
  if (t !== null) {
    e.teardown = null;
    const r = Mt, i = Kn, a = ke, s = oe;
    Ra(!0), Ct(null);
    try {
      t.call(null);
    } catch (o) {
      Hn(o, e.parent);
    } finally {
      Ra(r, i), gi(a), Ct(s);
    }
  }
}
function Oi(e, t = !1, r = null) {
  var i = r === null ? e.first : r.next;
  for (r === null && (e.first = e.last = null); i !== null; ) {
    var a = i.next;
    (i.f & Qe) !== 0 ? (r !== null && zn(i), Rs(i)) : ht(i, t), i = a;
  }
}
function Nf(e) {
  for (var t = e.first; t !== null; ) {
    var r = t.next;
    (t.f & Qe) !== 0 ? (zn(t), Rs(t)) : (t.f & et) === 0 && ht(t), t = r;
  }
}
function Rs(e) {
  e.parent = e.prev = e.next = null, Wl(e);
}
function ht(e, t = !0) {
  var r = !1;
  t && e.nodes !== null && e.nodes.end !== null && (Ef(
    e.nodes.start,
    /** @type {TemplateNode} */
    e.nodes.end
  ), r = !0), e.f |= Jr, Oi(e, t && !r), Ki(e);
  var i = e.nodes && e.nodes.t;
  if (i !== null)
    for (const s of i)
      s.stop();
  Ls(e), e.f ^= Jr, e.f |= Se;
  var a = e.parent;
  a !== null && a.first !== null && zn(e), e.next = e.prev = e.teardown = e.ctx = e.deps = e.dv = e.edges = e.fn = e.nodes = e.ac = e.b = e.r = null;
}
function Ef(e, t) {
  for (; e !== null; ) {
    var r = e === t ? null : /* @__PURE__ */ rn(e);
    Ts(
      /** @type {ChildNode} */
      e
    ), e = r;
  }
}
function zn(e) {
  var t = e.parent, r = e.prev, i = e.next;
  r !== null && (r.next = i), i !== null && (i.prev = r), t !== null && (t.first === e && (t.first = i), t.last === e && (t.last = r));
}
function Sr(e, t, r = !0) {
  var i = [];
  e.f |= Tn, Os(e, i, !0);
  var a = () => {
    r && ht(e), t && t();
  }, s = i.length;
  if (s > 0) {
    var o = ke, f = () => {
      if (!--s) {
        var _ = ke;
        try {
          o && (o.derived_cache?.clear(), gi(o)), a();
        } finally {
          o && gi(_);
        }
      }
    };
    for (var v of i)
      v.out(f);
  } else
    a();
}
function Os(e, t, r) {
  if ((e.f & Be) === 0) {
    e.f ^= Be;
    var i = e.nodes && e.nodes.t;
    if (i !== null)
      for (const f of i)
        (f.is_global || r) && t.push(f);
    for (var a = e.first; a !== null; ) {
      var s = a.next;
      if ((a.f & (Qe | xe)) === 0) {
        var o = (a.f & wr) !== 0 || // If this is a branch effect without a block effect parent,
        // it means the parent block effect was pruned. In that case,
        // transparency information was transferred to the branch effect.
        (a.f & et) !== 0 && (e.f & dt) !== 0;
        Os(a, t, o ? r : !1);
      }
      a = s;
    }
  }
}
function jt(e) {
  if ((e.f & (Tn | Be)) !== 0) {
    var t = (e.f & xe) === 0;
    t && (e.f &= ~Tn), Ps(e, !0, t);
  }
}
function Ps(e, t, r) {
  e.f &= ~Be;
  var i = kr;
  ((e.f & (be | Fe)) !== 0 || i) && Et.ensure().schedule(e, Fe);
  for (var a = e.first; a !== null; ) {
    var s = a.next, o = (a.f & wr) !== 0 || (a.f & et) !== 0;
    (a.f & (Tn | Qe | xe)) === 0 && Ps(a, o ? t : !1, r), a = s;
  }
  var f = e.nodes && e.nodes.t;
  if (r && f !== null)
    for (const v of f)
      (v.is_global || t) && v.in();
}
function Bs(e, t) {
  if (e.nodes)
    for (var r = e.nodes.start, i = e.nodes.end; r !== null; ) {
      var a = r === i ? null : /* @__PURE__ */ rn(r);
      Wt(t, r), r = a;
    }
}
let La = !1;
function Cf() {
  La || (La = !0, Cs(
    document,
    "reset",
    (e) => {
      if (!(e.target instanceof HTMLFormElement)) return;
      const t = e.target;
      Promise.resolve().then(function r() {
        if (e.eventPhase !== Event.NONE) {
          setTimeout(r);
          return;
        }
        if (!e.defaultPrevented) {
          var i = (
            /** @type {HTMLFormControlsCollection} */
            Reflect.get(HTMLFormElement.prototype, "elements", t)
          );
          for (const a of i)
            a[bn]?.();
        }
      });
    },
    // In the capture phase to guarantee we get noticed of it (no possibility of stopPropagation)
    { capture: !0 }
  ));
}
function Hs(e) {
  var t = oe, r = ce;
  Ct(null), Jt(null);
  try {
    return e();
  } finally {
    Ct(t), Jt(r);
  }
}
function Pi(e, t, r, i = r) {
  e.addEventListener(t, () => Hs(r));
  const a = (
    /** @type {any} */
    e[bn]
  );
  a ? e[bn] = () => {
    a(), i(!0);
  } : e[bn] = () => i(!0), Cf();
}
function qs(e, t) {
  return t !== null && typeof t == "object" ? e.some((r) => r === t || yi(r) === t) : e.includes(t);
}
let Mt = !1, Kn = 0;
function Ra(e, t = Xr) {
  Mt = e, Kn = t;
}
let zs = { v: void 0, wv: 0, e: !1, assigned: !1 }, oe = null, xn = null, St = !1;
function Ct(e) {
  oe = e;
}
let ce = null;
function Jt(e) {
  ce = e;
}
let Tt = null;
function Ks(e) {
  oe !== null && ((oe.f & Vr) !== 0 || (oe.f & fe) !== 0) && (Tt ??= /* @__PURE__ */ new Set()).add(e);
}
let we = null, Gr = null, wt = null;
function Mf(e) {
  xn !== null && (wt ??= []).push(e);
}
let Xr = 1;
const Fs = [];
let at = 1, mr = 1;
function Bi() {
  return mr - at - (we === null ? 0 : we.length);
}
let Af = 0, ar = 0;
function Oa(e) {
  ar = e;
}
let Zr = 0, Us = null, Dn = 0;
function Hi() {
  (Zr !== 0 || Nt !== null) && (Us?.clear(), Dn = Li());
}
function If() {
  Zr = 0, Us = null;
}
function qi(e = !1) {
  return e || Hi(), ++Xr;
}
function js(e) {
  return En(e), e.wv;
}
function ki(e, t, r = null) {
  if (e !== null)
    for (var i = 0; i < t.length; i++) {
      var a = js(e[i]);
      if (fr(r)) return !0;
      if (a !== t[i]) return !1;
    }
  return !0;
}
function Gs(e, t, r = null, i = null) {
  if (e !== null)
    for (var a = 0; a < e.length; a++) {
      if (fr(r)) return !1;
      var s = e[a];
      if ((s.f & fe) === 0) {
        if (js(s) > t) return !0;
        continue;
      }
      var o = (
        /** @type {Derived} */
        s
      );
      if (En(
        /** @type {Derived} */
        s
      ), fr(r)) return !1;
      if (o.wv > t) {
        var f = o === s ? (s.f & ot) !== 0 : !("dv" in o);
        if (f) return !0;
        if (i === null)
          i = /* @__PURE__ */ new Set();
        else if (i.has(o))
          continue;
        if (Gs(
          /** @type {DerivedRecord} */
          o.deps,
          t,
          r,
          i
        ))
          return !0;
        i.add(o);
      }
    }
  return !1;
}
function Ws(e) {
  return (e.f & (dt | yr)) !== 0 && Ne?.get_record(e) || e;
}
function Js(e) {
  var t = (e.f & fe) !== 0 ? (
    /** @type {Derived} */
    e.parent
  ) : (
    /** @type {Effect} */
    e
  );
  return fr(t) ? null : t;
}
function fr(e) {
  return e !== null && (e.f & Se) !== 0;
}
function zi(e) {
  var t = e.f;
  if ((t & (be | Fe)) === 0)
    return !1;
  if ((t & (be | ot)) === be) return !0;
  var r = Js(e);
  if ((t & ot) !== 0) {
    if (Gs(e.deps, e.wv, r)) return !0;
  } else {
    var i = Ws(e), a = i.deps, s = i.dv;
    if (s === null) return !0;
    if (Zr !== 0 && (t & ($e | fe)) === fe && Nt === null) {
      var o = (
        /** @type {Derived} */
        e
      ), f = Dn;
      if (o.mv === f) return !1;
      if (!ki(a, s, r)) return !0;
      f === Dn && !fr(r) && (o.mv = f);
    } else if (!ki(a, s, r))
      return !0;
  }
  return fr(r) || (t & $e) !== 0 && Ue(e, 0), !1;
}
function Vs(e, t, r, i = be) {
  var a = e.reactions;
  if (a !== null && !(Tt !== null && Tt.has(e)))
    for (var s = 0; s < a.length; s++) {
      var o = a[s];
      if ((o.f & fe) !== 0) {
        var f = (
          /** @type {Derived} */
          o
        );
        if (f.mv === r) continue;
        f.mv = r, Vs(f, t, r, Fe);
      } else t === o && Et.ensure().schedule(t, i);
    }
}
let pr = null;
function Df(e) {
  return (e & yr) === 0 && (e & (dt | Gt)) !== (dt | Gt) ? !1 : Ne !== null && Ne === he;
}
function Ys(e) {
  var t = we, r = at, i = Gr, a = wt, s = oe, o = xn, f = Tt, v = je, _ = St, c = ar, d = e.f, m = e.deps;
  at = mr, we = /** @type {null | Value[]} */
  null, Gr = null, wt = null, oe = (d & (et | Qe)) === 0 ? e : null, Tt = null, xn = e, Nn(e.ctx), St = !1, ar = ++Af;
  var w = pr;
  pr = null;
  try {
    e.f |= Vr;
    var k = (
      /** @type {Function} */
      e.fn
    ), D = k();
    if (e.f |= Gt, Ba(e, d, D, !1), wt !== null && vs() && !St && // bail out if the effect didn't read anything
    mr > at && (e.f & (fe | Fe | be)) === 0)
      for (var p = Li(), S = 0; S < /** @type {Source[]} */
      wt.length; S++)
        Vs(
          wt[S],
          /** @type {Effect} */
          e,
          p
        );
    return wt !== null && s !== null && s === o && s !== e && (a === null ? a = wt : a.push(.../** @type {Source[]} */
    wt)), D;
  } catch (T) {
    var E = T;
    try {
      ef && d & fe, E = yf(T);
    } finally {
      Ba(e, d, E, E === T);
    }
    return E;
  } finally {
    pr?.signal, we !== null && Pa(we, we.length), m !== null && Pa(m, Bi()), e.f ^= Vr, mr = at, at = r, we = t, Gr = i, wt = a, oe = s, xn = o, Tt = f, Nn(v), St = _, ar = c, pr = w;
  }
}
function Pa(e, t) {
  if (at === 1)
    for (let r = 0; r < t; r++) e[r].rv = 0;
  else
    for (let r = t - 1; r >= 0; r--) e[r].rv = /** @type {number} */
    Fs.pop();
}
function Ba(e, t, r, i) {
  var a = e.deps, s = mr - at, o = e.dv;
  if ((e.f & Se) === 0) {
    if ((t & fe) !== 0 && Mt) {
      Hf(a, s, t, r, i);
      return;
    }
    if ((t & fe) !== 0 && Nt === null && or !== null && or.next !== null && Rf(
      /** @type {Derived} */
      e,
      t
    ), we === null && Nt === null && o !== null && s === a?.length && e.edges === a && (t & (dt | yr)) === 0) {
      for (var f = 0; f < s; f++) o[f] = a[f].wv;
      o.length !== s && (o.length = s), (t & fe) !== 0 && Xs(
        /** @type {Derived} */
        e,
        r,
        i
      );
      return;
    }
    Lf(e, t, s, r, i);
  }
}
function Xs(e, t, r) {
  var i = e.f & ~ot;
  (r || (i & st) !== 0 || !e.equals(t)) && (e.v = t, e.wv = qi(!0), i = r ? i | st : i & ~st), e.f = i, tn(e);
}
function Lf(e, t, r, i, a) {
  var s = Df(t), o = e.deps, f = o, v = Bi();
  (we !== null || v !== o?.length) && (f = v === 0 ? we : (
    /** @type {Value[]} */
    o.slice(0, v).concat(we ?? [])
  ));
  for (var _ = (!s && Nt === null ? e.dv : Gr) ?? [], c, d = 0; d < r; d++) _[d] = /** @type {Value[]} */
  f[d].wv;
  _.length !== r && (_.length = r);
  var m = s || Qs(e), w = Sf() && (e.f & $e) !== 0, k = e.edges;
  if (s && k !== null) {
    if (we !== null) {
      e.edges = k = k.slice();
      for (c of we)
        Nr.call(k, c) || (k.push(c), w && (c.reactions ??= []).push(e));
    }
  } else if (!m && k === o) {
    if (k !== null)
      for (d = v; d < k.length; d++) Ln(e, k[d]);
    if (w && we !== null)
      for (c of we) (c.reactions ??= []).push(e);
    e.edges = f;
  } else {
    var D = new Set(f);
    if (m)
      for (var p = or; p !== null; p = p.next)
        for (c of p.records?.get(e)?.deps ?? []) D.add(c);
    var S = m ? Array.from(D) : f;
    for (c of k ?? [])
      D.delete(c) || Ln(e, c);
    if (w)
      for (c of D) (c.reactions ??= []).push(e);
    e.edges = S;
  }
  if (s) {
    var E = (
      /** @type {Batch} */
      Ne
    );
    (E.records ??= /* @__PURE__ */ new Map()).set(
      e,
      (t & fe) !== 0 ? {
        deps: f,
        dv: _,
        v: i,
        e: a,
        wv: Of(
          /** @type {Derived} */
          e
        ),
        ac: pr
      } : { deps: f, dv: _, ac: pr }
    );
  } else
    e.deps = f, e.dv = _, (t & fe) !== 0 && (Xs(
      /** @type {Derived} */
      e,
      i,
      a
    ), Ne?.records?.delete(e));
}
function Rf(e, t) {
  var r = e.dv;
  if (
    // no valid run, or one that doesn't depend on anything — which is only run again if it was invalidated
    !(r === null || r.length === 0 || // an assigned value isn't a run, see `get_view`
    (t & ot) !== 0)
  )
    for (var i, a = or; a !== null; a = a.next)
      a !== Ne && !a.records?.has(e) && (i ??= {
        deps: e.deps,
        dv: r.slice(),
        v: e.v,
        wv: e.wv,
        e: (t & st) !== 0
      }, (a.records ??= /* @__PURE__ */ new Map()).set(e, i));
}
function Of(e, t, r, i) {
  return e.wv;
}
function Zs(e, t) {
  if (e.deps = t.deps, e.dv = (e.f & fe) !== 0 ? t.dv.slice() : t.dv, (e.f & fe) !== 0) {
    var r = (
      /** @type {Derived} */
      e
    );
    r.v = t.v, r.wv = /** @type {number} */
    t.wv, r.f = (t.e ? r.f | st : r.f & ~st) & ~ot, tn(r);
  }
  e.ac = t.ac ?? null, t.ac = null;
}
function Qs(e) {
  for (var t = or; t !== null; t = t.next)
    if (t.records?.has(e)) return !0;
  return !1;
}
function Pf(e) {
  var t = e.edges, r = e.deps;
  if (!(t === r || Qs(e))) {
    for (
      var i of
      /** @type {Value[]} */
      t
    )
      (r === null || !Nr.call(r, i)) && Ln(e, i);
    e.edges = r;
  }
}
function $s(e, t) {
  var r = e.reactions ??= [];
  Nr.call(r, t) || r.push(t);
}
function Ln(e, t) {
  let r = t.reactions;
  if (r !== null) {
    var i = rl.call(r, e);
    if (i !== -1) {
      var a = r.length - 1;
      a === 0 ? r = t.reactions = null : (r[i] = r[a], r.pop());
    }
  }
  if (r === null && (t.f & fe) !== 0 && // Destroying a child effect while updating a parent effect can cause a dependency to appear
  // to be unused, when in fact it is used by the currently-updating parent. Checking `new_deps`
  // allows us to skip the expensive work of disconnecting and immediately reconnecting it
  (we === null || !Nr.call(we, t))) {
    var s = (
      /** @type {Derived} */
      t
    );
    (s.f & $e) !== 0 && (s.f ^= $e), s.v !== Pe && tn(s), Fl(s), Ki(s);
  }
}
function Ki(e) {
  var t = e.edges;
  if (t !== null)
    for (var r = 0; r < t.length; r++)
      Ln(e, t[r]);
}
function Qr(e) {
  var t = e.f;
  if ((t & Se) === 0) {
    Ue(e, 0);
    var r = ce;
    ce = e;
    try {
      if ((t & (dt | ll)) !== 0 ? Nf(e) : Oi(e), Ls(e), (e.f & Se) !== 0) return;
      var i = Ys(e);
      e.teardown = typeof i == "function" ? i : null, (t & (et | Qe)) === 0 && (e.wv = Xr);
      var a;
    } finally {
      ce = r;
    }
  }
}
async function it() {
  await Promise.resolve(), Vl();
}
function n(e) {
  var t = e.f, r = (t & fe) !== 0, i = !1, a = null, s = !1;
  if (oe !== null && !St) {
    var o = ce !== null && (ce.f & Se) !== 0;
    if (!o && (Tt === null || !Tt.has(e))) {
      i = r && (e.f & $e) === 0 && (oe.f & $e) !== 0;
      var f = oe.deps;
      if ((oe.f & Vr) !== 0)
        e.rv < at && (at !== 1 && Fs.push(e.rv), e.rv = mr++, we !== null ? we.push(e) : (f === null || f[e.rv - at] !== e) && (we = [e])), s = !0;
      else {
        a = oe;
        var v = oe.edges;
        (v === null || !Nr.call(v, e)) && (oe.edges = v === null ? [e] : [...v, e]), $s(e, oe);
      }
    }
  }
  if (Mt) {
    var _ = to(e);
    if (_ !== void 0) {
      if (_.e) throw _.v;
      return _.v;
    }
  }
  var c;
  if (r) {
    var d = (
      /** @type {Derived} */
      e
    ), m = (t & Gt) === 0 && d.edges === null;
    if (i && (d.f |= $e), (t & $e) === 0 && !m) {
      var w = Zr === 0;
      w && (Zr = 1, Dn = Li());
      try {
        Nt === null && En(d);
      } finally {
        w && If(), i && (_s(d), eo(d));
      }
    } else
      En(d);
    if (c !== void 0 && s) {
      var k = e.rv - at, D = Gr ??= new Array(k + 1), p = D[k];
      p === void 0 ? D[k] = c.wv : p !== c.wv && (D[k] = -1);
    }
  }
  if (a !== null && Bf(a, e, c === void 0 ? e.wv : c.wv), c !== void 0 && c !== e) {
    if (c.e) throw c.v;
    return c.v;
  }
  if ((e.f & st) !== 0)
    throw e.v;
  return e.v;
}
function Bf(e, t, r) {
  var i = Ws(e), a = i.deps;
  i.dv !== null && (a === null || !Nr.call(a, t)) && (i.deps = a === null ? [t] : [...a, t], i.dv.push(r));
}
function eo(e) {
  if (e.f |= $e, e.edges !== null)
    for (const t of e.edges)
      $s(t, e), (t.f & fe) !== 0 && (t.f & $e) === 0 && (_s(
        /** @type {Derived} */
        t
      ), eo(
        /** @type {Derived} */
        t
      ));
}
function Hf(e, t, r, i, a) {
  for (var s = 0, o = Bi(), f = 0; f < t; f++) {
    var v = f < o ? (
      /** @type {Value[]} */
      e[f]
    ) : (
      /** @type {Value[]} */
      we[f - o]
    );
    s = Math.max(s, ro(v));
  }
  zs = {
    v: i,
    wv: s,
    e: a,
    assigned: (r & ot) !== 0
  };
}
function to(e) {
  var t = e.wv > Kn ? void 0 : ke?.reverted_values.get(e);
  if ((e.f & fe) === 0) return t;
  var r = (
    /** @type {Derived} */
    e
  ), i = (ke ?? Cn()).derived_cache ??= /* @__PURE__ */ new Map(), a = i.get(r);
  if (a !== void 0) return a;
  var s = t ?? Nt?.get(r), o = s === void 0 ? (r.f & ot) !== 0 : s.assigned, f = s === void 0 && !o ? r.dv : null, v = r.deps ?? [], _ = o || f !== null, c = f?.length ?? v.length;
  s ??= {
    v: r.v,
    wv: r.wv,
    e: (r.f & st) !== 0,
    assigned: (r.f & ot) !== 0
  };
  for (var d = 0; _ && d < c; d++) {
    var m = ro(v[d]);
    _ = f === null ? m <= s.wv : m === f[d];
  }
  return _ ? a = s : (Ii(r), a = zs, s.wv < a.wv && !s.e && !a.e && r.equals.call(s, a.v) && (a.wv = s.wv)), i.set(r, a), a;
}
function ro(e) {
  return (to(e) ?? Nt?.get(e) ?? e).wv;
}
function Mr(e) {
  var t = St;
  try {
    return St = !0, e();
  } finally {
    St = t;
  }
}
const qf = ["touchstart", "touchmove"];
function zf(e) {
  return qf.includes(e);
}
const Kr = /* @__PURE__ */ Symbol("events"), Sn = /* @__PURE__ */ Symbol("propagation stopped at"), no = /* @__PURE__ */ new Set(), xi = /* @__PURE__ */ new Set();
function Kf(e, t, r, i = {}) {
  function a(...s) {
    var o = (
      /** @type {Event} */
      s[0]
    );
    if (i.capture || Si.call(t, o), i.capture || o[Sn] !== t)
      return Hs(() => r?.call(this, o));
  }
  return Cs(t, e, a, i), a;
}
function Le(e, t, r, i, a) {
  var s = { capture: i, passive: a }, o = Kf(e, t, r, s);
  // if there's a renderer we will never add to body, window or document.
  (t === document.body || // @ts-ignore
  t === window || // @ts-ignore
  t === document || // Firefox has quirky behavior, it can happen that we still get "canplay" events when the element is already removed
  t instanceof HTMLMediaElement) && Ms(() => {
    gf(t, e, o, s);
  });
}
function H(e, t, r) {
  (t[Kr] ??= {})[e] = r;
}
function Ar(e) {
  for (var t = 0; t < e.length; t++)
    no.add(e[t]);
  for (var r of xi)
    r(e);
}
const pn = /* @__PURE__ */ new Map();
function Ff(e) {
  var t = /* @__PURE__ */ new Set(), r = (i) => {
    for (var a = 0; a < i.length; a++) {
      var s = i[a];
      if (!t.has(s)) {
        t.add(s);
        var o = zf(s);
        for (const _ of [e, document]) {
          var f = pn.get(_);
          f === void 0 && (f = /* @__PURE__ */ new Map(), pn.set(_, f));
          var v = f.get(s);
          v === void 0 ? (_.addEventListener(s, Si, { passive: o }), f.set(s, 1)) : f.set(s, v + 1);
        }
      }
    }
  };
  return r(On(no)), xi.add(r), () => {
    for (var i of t)
      for (const o of [e, document]) {
        var a = (
          /** @type {Map<string, number>} */
          pn.get(o)
        ), s = (
          /** @type {number} */
          a.get(i)
        );
        --s == 0 ? (o.removeEventListener(i, Si), a.delete(i), a.size === 0 && pn.delete(o)) : a.set(i, s);
      }
    xi.delete(r);
  };
}
let ii = null, ai = !1;
function Si(e) {
  var t = this, r = e.cancelBubble;
  if (!(r && e[Sn] === t)) {
    r || delete e[Sn];
    var i = (
      /** @type {Node} */
      t.ownerDocument
    ), a = e.type, s = e.composedPath?.() || [], o = (
      /** @type {null | Element} */
      s[0] || e.target
    );
    ii = e, ai || (ai = !0, setTimeout(() => {
      ai = !1, ii = null;
    }));
    var f = 0, v = ii === e && e[Kr];
    if (v) {
      var _ = s.indexOf(v);
      if (_ !== -1 && (t === document || t === /** @type {any} */
      window)) {
        e[Kr] = t;
        return;
      }
      var c = s.indexOf(t);
      if (c === -1)
        return;
      _ <= c && (f = _);
    }
    if (o = /** @type {Element} */
    s[f] || e.target, o !== t) {
      es(e, "currentTarget", {
        configurable: !0,
        get() {
          return o || i;
        }
      });
      var d = oe, m = ce;
      Ct(null), Jt(null);
      try {
        for (var w, k = []; o !== null && o !== t; ) {
          try {
            var D = o[Kr]?.[a];
            D != null && (!/** @type {any} */
            o.disabled || // DOM could've been updated already by the time this is reached, so we check this as well
            // -> the target could not have been disabled because it emits the event in the first place
            e.target === o) && D.call(o, e);
          } catch (p) {
            w ? k.push(p) : w = p;
          }
          if (e.cancelBubble) {
            r || (e[Sn] = t);
            break;
          }
          f++, o = f < s.length ? (
            /** @type {Element} */
            s[f]
          ) : null;
        }
        if (w) {
          for (let p of k)
            queueMicrotask(() => {
              throw p;
            });
          throw w;
        }
      } finally {
        o = null, e[Kr] = t, delete e.currentTarget, Ct(d), Jt(m);
      }
    }
  }
}
const Uf = (
  // We gotta write it like this because after downleveling the pure comment may end up in the wrong location
  globalThis?.window?.trustedTypes && /* @__PURE__ */ globalThis.window.trustedTypes.createPolicy("svelte-trusted-html", {
    /** @param {string} html */
    createHTML: (e) => e
  })
);
function jf(e) {
  return (
    /** @type {string} */
    Uf?.createHTML(e) ?? e
  );
}
function io(e) {
  var t = of("template");
  return pf(t, jf(e.replaceAll("<!>", "<!---->"))), t.content;
}
function $r(e, t) {
  var r = (
    /** @type {Effect} */
    ce
  );
  r.nodes === null && (r.nodes = { start: e, end: t, a: null, t: null });
}
// @__NO_SIDE_EFFECTS__
function N(e, t) {
  var r = (t & wl) !== 0, i, a = !e.startsWith("<!>");
  return () => {
    i === void 0 && (i = io(a ? e : "<!>" + e), r || (i = /** @type {TemplateNode} */
    /* @__PURE__ */ lr(i)));
    var s = (
      /** @type {TemplateNode} */
      Es(i, !0)
    );
    if (r) {
      var o = (
        /** @type {TemplateNode} */
        /* @__PURE__ */ lr(s)
      ), f = (
        /** @type {TemplateNode} */
        xs(s)
      );
      $r(o, f);
    } else
      $r(s, s);
    return s;
  };
}
// @__NO_SIDE_EFFECTS__
function Gf(e, t, r = "svg") {
  var i = !e.startsWith("<!>"), a = `<${r}>${i ? e : "<!>" + e}</${r}>`, s;
  return () => {
    if (!s) {
      var o = (
        /** @type {DocumentFragment} */
        io(a)
      ), f = (
        /** @type {Element} */
        /* @__PURE__ */ lr(o)
      );
      s = /** @type {Element} */
      /* @__PURE__ */ lr(f);
    }
    var v = (
      /** @type {TemplateNode} */
      Es(s, !0)
    );
    return $r(v, v), v;
  };
}
// @__NO_SIDE_EFFECTS__
function Wf(e, t) {
  return /* @__PURE__ */ Gf(e, t, "svg");
}
function Dt(e = "") {
  {
    var t = af(e + "");
    return $r(t, t), t;
  }
}
function Kt() {
  var e = In(), t = lf(""), r = xr();
  return Wt(e, t), Wt(e, r), $r(t, r), e;
}
function y(e, t) {
  e !== null && Pn(
    e,
    /** @type {Node} */
    t
  );
}
var Jf = wr | en;
class Vf {
  /** @type {Boundary | null} */
  parent;
  is_pending = !1;
  /**
   * API-level transformError transform function. Transforms errors before they reach the `failed` snippet.
   * Inherited from parent boundary, or defaults to identity.
   * @type {(error: unknown) => unknown}
   */
  transform_error;
  /** @type {TemplateNode} */
  #r;
  /** @type {TemplateNode | null} */
  #l = null;
  /** @type {BoundaryProps} */
  #e;
  /** @type {((anchor: Node) => void)} */
  #n;
  /** @type {Effect} */
  #i;
  /** @type {Effect | null} */
  #a = null;
  /** @type {Effect | null} */
  #t = null;
  /** @type {Effect | null} */
  #s = null;
  /** @type {DocumentFragment | null} */
  #o = null;
  /**
   * The number of pending async deriveds/expressions. Public so that `pending()` can
   * create the `effect_pending` source with the current count
   */
  local_pending_count = 0;
  #T = !1;
  /**
   * User effects created inside this boundary. They will run when the boundary is revealed
   * @type {Effect[]}
   */
  #u = [];
  /**
   * A source containing the number of pending async deriveds/expressions.
   * Only created if `$effect.pending()` is used inside the boundary,
   * otherwise updating the source results in needless `Batch.ensure()`
   * calls followed by no-op flushes. Created and cleared by `pending()` (outside the class, so
   * that `createSubscriber` is tree-shaken when `$effect.pending()` is unused)
   * @type {Source<number> | null}
   */
  effect_pending = null;
  /**
   * Subscribes the current reaction to `effect_pending`. Created by `pending()` on first use
   * @type {(() => void) | null}
   */
  effect_pending_subscriber = null;
  /**
   * @param {TemplateNode} node
   * @param {BoundaryProps} props
   * @param {((anchor: Node) => void)} children
   * @param {((error: unknown) => unknown) | undefined} [transform_error]
   */
  constructor(t, r, i, a) {
    this.#r = t, this.#e = r, this.#n = (s) => {
      var o = (
        /** @type {Effect} */
        ce
      );
      o.b = this, o.f |= ns, i(s);
    }, this.parent = /** @type {Effect} */
    ce.b, this.transform_error = a ?? this.parent?.transform_error ?? ((s) => s), this.#i = qn(() => {
      this.#_();
    }, Jf);
  }
  #b() {
    try {
      this.#a = Ut(() => this.#n(this.#r));
    } catch (t) {
      this.error(t);
    }
  }
  /**
   * @param {unknown} error The deserialized error from the server's hydration comment
   */
  #c(t) {
    const r = this.#e.failed, { reset: i, invoke_onerror: a } = this.#h(t);
    Mi(a), r && (this.#s = Ut(() => {
      r(
        this.#r,
        () => t,
        () => i
      );
    }));
  }
  /**
   * Creates the `reset` function for a failed boundary, along with a function
   * that invokes `onerror` with it (if provided)
   * @param {unknown} error
   * @returns {{ reset: () => void, invoke_onerror: () => void }}
   */
  #h(t) {
    var r = !1, i = !1;
    const a = () => {
      if (!this.#v()) {
        if (r) {
          Sl();
          return;
        }
        r = !0, i && Pl(), this.#s !== null && Sr(this.#s, () => {
          this.#s = null;
        }), this.#p(() => {
          this.#_();
        });
      }
    };
    return { reset: a, invoke_onerror: () => {
      if (!this.#v())
        try {
          i = !0, this.#e.onerror?.(t, a), i = !1;
        } catch (o) {
          Hn(o, this.#i && this.#i.parent);
        }
    } };
  }
  #v() {
    return (this.#i.f & (Se | Jr)) !== 0;
  }
  #w() {
    this.#e.pending;
  }
  #_() {
    try {
      this.local_pending_count = 0, this.#a = Ut(() => {
        this.#n(this.#r);
      });
      const i = kr ? this.#e.pending : void 0;
      var t = Et.ensure(), r;
      i && this.is_ready(t);
    } catch (i) {
      this.error(i);
    }
  }
  /**
   * Defer an effect inside a pending boundary until the boundary resolves
   * @param {Effect} effect
   */
  defer_effect(t) {
    this.#u.push(t);
  }
  /**
   * @template T
   * @param {() => T} fn
   */
  #p(t) {
    var r = ce, i = oe, a = je;
    Jt(this.#i), Ct(this.#i), Nn(this.#i.ctx);
    try {
      return Et.ensure().with_view(t);
    } finally {
      Jt(r), Ct(i), Nn(a);
    }
  }
  /**
   * @param {Batch} batch
   */
  is_ready(t) {
    return t.is_boundary_ready(
      /** @type {Effect} */
      this.#a
    );
  }
  reveal() {
    this.is_pending = !1, this.#t && Sr(this.#t, () => {
      this.#t = null;
    }), this.#o && (Pn(this.#r, this.#o), this.#o = null);
  }
  /**
   * @param {Effect[]} queue
   */
  queue_effects(t) {
    for (const r of this.#u)
      Ue(r, be), t.push(r);
    this.#u.length = 0;
  }
  /**
   * Update the source that powers `$effect.pending()` inside this boundary.
   * Do not call from inside the class
   * @param {1 | -1} d
   */
  update_effect_pending(t) {
  }
  /** @param {unknown} error */
  error(t) {
    throw t;
  }
  /**
   * @param {unknown} error
   */
  #y(t) {
  }
}
function F(e, t) {
  var r = t == null ? "" : typeof t == "object" ? `${t}` : t;
  r !== /** @type {any} */
  (e[pi] ??= Ns(e)) && (e[pi] = r, cf(e, `${r}`));
}
function Yf(e, t) {
  return Xf(e, t);
}
function Xf(e, t) {
  return Zf(e, t);
}
function Zf(e, { target: t, anchor: r, props: i = {}, events: a, context: s, intro: o = !0, transformError: f, renderer: v }) {
  var _ = void 0, c = Tf(() => {
    var d = r ?? /** @type {Text} */
    Wt(
      /** @type {Node} */
      t,
      xr()
    );
    new Vf(
      /** @type {TemplateNode} */
      d,
      {
        pending: () => {
        }
      },
      (w) => {
        Er({});
        var k = (
          /** @type {ComponentContext} */
          je
        );
        s && (k.c = s), a && (i.$$events = a), _ = e(w, i) || Ai(), Cr();
      },
      f
    );
    var m = v ? null : Ff(
      /** @type {EventTarget} */
      t
    );
    return () => {
      if (m?.(), d !== r) {
        var w = Ss(
          /** @type {Node} */
          d
        );
        w && uf(
          w,
          /** @type {ChildNode} */
          d
        );
      }
    };
  });
  return Qf.set(_, c), _;
}
let Qf = /* @__PURE__ */ new WeakMap();
class ao {
  /** @type {TemplateNode} */
  anchor;
  /** @type {Map<Batch, Key>} */
  #r = /* @__PURE__ */ new Map();
  /**
   * Map of keys to effects that are currently rendered in the DOM.
   * These effects are visible and actively part of the document tree.
   * Example:
   * ```
   * {#if condition}
   * 	foo
   * {:else}
   * 	bar
   * {/if}
   * ```
   * Can result in the entries `true->Effect` and `false->Effect`
   * @type {Map<Key, Effect>}
   */
  #l = /* @__PURE__ */ new Map();
  /**
   * Similar to #onscreen with respect to the keys, but contains branches that are not yet
   * in the DOM, because their insertion is deferred.
   * @type {Map<Key, Branch>}
   */
  #e = /* @__PURE__ */ new Map();
  /**
   * Keys of effects that are currently outroing
   * @type {Set<Key>}
   */
  #n = /* @__PURE__ */ new Set();
  /**
   * Whether to pause (i.e. outro) on change, or destroy immediately.
   * This is necessary for `<svelte:element>`
   */
  #i = !0;
  /**
   * The renderer that was active when this BranchManager was created.
   * Needed so that #commit can push the correct renderer when doing DOM operations
   * outside of an effect context (e.g. as a batch commit callback).
   * @type {Renderer | null}
   */
  #a = null;
  /** @type {((batch: Batch) => void) | null} */
  #t = null;
  /**
   * @param {TemplateNode} anchor
   * @param {boolean} transition
   */
  constructor(t, r = !0) {
    this.anchor = t, this.#i = r, this.#a = ds;
  }
  /**
   * @param {Effect | null} block The controlling block for deferred commits
   * @param {Batch} batch
   */
  #s(t, r) {
    if (this.#r.has(r)) {
      if (t && r.is_skipped(t)) {
        Ue(t, be), this.#o(r);
        return;
      }
      var i = (
        /** @type {Key} */
        this.#r.get(r)
      ), a = this.#l.get(i);
      if (a)
        jt(a), this.#n.delete(i);
      else {
        var s = this.#e.get(i);
        s && (this.#l.set(i, s.effect), this.#e.delete(i), Ts(
          /** @type {ChildNode} */
          xs(s.fragment)
        ), Pn(this.anchor, s.fragment), a = s.effect, a.f &= ~xe, jt(a));
      }
      this.#o(r);
      for (const [o, f] of this.#l) {
        if (o === i || this.#n.has(o)) continue;
        const v = () => {
          if (Array.from(this.#r.values()).includes(o)) {
            var c = In();
            Bs(f, c), f.f |= xe, jt(f), Wt(c, xr()), this.#e.set(o, { effect: f, fragment: c });
          } else
            ht(f);
          this.#n.delete(o), this.#l.delete(o);
        };
        this.#i || !a ? (this.#n.add(o), Sr(f, v, !1)) : v();
      }
    }
  }
  /**
   * @param {Batch} batch
   */
  #o = (t) => {
    for (const i of this.#r.keys())
      (i === t || !i.linked) && this.#r.delete(i);
    const r = Array.from(this.#r.values());
    for (const [i, a] of this.#e)
      r.includes(i) || (ht(a.effect), this.#e.delete(i));
  };
  /**
   *
   * @param {any} key
   * @param {null | ((target: TemplateNode) => void)} fn
   */
  ensure(t, r) {
    var i = (
      /** @type {Batch} */
      he
    ), a = ws();
    if (r && !this.#l.has(t) && !this.#e.has(t))
      if (a) {
        var s = In(), o = xr();
        Wt(s, o);
        var f = Ut(() => r(o));
        f.f |= xe, i.unskip_new_effect(f), this.#e.set(t, { effect: f, fragment: s });
      } else
        this.#l.set(
          t,
          Ut(() => r(this.anchor))
        );
    if (this.#r.set(i, t), a || kr) {
      for (const [_, c] of this.#l)
        _ === t ? i.unskip_effect(c) : i.skip_effect(c);
      for (const [_, c] of this.#e)
        _ === t ? i.unskip_effect(c.effect) : i.skip_effect(c.effect);
      this.#t ??= this.#s.bind(this, ce), i.oncommit(this.#t), i.ondiscard(this.#o);
    } else if (this.#s(null, i), i !== null && i.has_skipped_branches) {
      var v = this.#l.get(t);
      v !== void 0 && i.unskip_effect(v);
    }
  }
}
function O(e, t, r = !1) {
  var i = new ao(e), a = r ? wr : 0;
  function s(o, f) {
    i.ensure(o, f);
  }
  qn(() => {
    var o = !1;
    t((f, v = 0) => {
      o = !0, s(v, f);
    }), o || s(-1, null);
  }, a);
}
const $f = /* @__PURE__ */ Symbol("NaN");
function Ha(e, t, r) {
  var i = new ao(e);
  qn(() => {
    var a = t();
    a !== a && (a = /** @type {any} */
    $f), i.ensure(a, r);
  });
}
function Xe(e) {
  return typeof e == "object" ? eu(e) : e ?? "";
}
const qa = /[ \t\n\r\f\v\u00a0\ufeff]+/;
function eu(e) {
  var t = [], r = /* @__PURE__ */ new Map();
  function i(o) {
    var f = t.length;
    if (t.push(o), !qa.test(o)) {
      var v = r.get(o);
      v ? v.push(f) : r.set(o, [f]);
    }
  }
  function a() {
    for (t.pop(); t[t.length - 1] === ""; ) t.pop();
  }
  function s(o) {
    if (o) {
      if (typeof o == "string" || typeof o == "number") {
        t.length && i(" ");
        for (var f of ("" + o).match(
          /[^ \t\n\r\f\v\u00a0\ufeff]+|[ \t\n\r\f\v\u00a0\ufeff]/g
        ) || [])
          i(f);
      } else if (Tr(o))
        for (var v = 0; v < o.length; v++)
          s(o[v]);
      else if (typeof o == "object")
        for (var _ in o) {
          var c = o[_];
          if (c && _)
            s(_);
          else if (c === !1)
            for (var d of _.split(qa)) {
              var m = r.get(d);
              if (m) {
                r.delete(d);
                for (var w of m)
                  w < t.length - 2 ? t[w] = t[w + 1] = "" : (a(), a());
              }
            }
        }
    }
  }
  return s(e), t.join("");
}
function tu(e, t, r) {
  var i = e == null ? "" : "" + e;
  return i === "" ? null : i;
}
function za(e, t = !1) {
  var r = t ? " !important;" : ";", i = "";
  for (var a of Object.keys(e)) {
    var s = e[a];
    s != null && s !== "" && (i += " " + a + ": " + s + r);
  }
  return i;
}
function ru(e, t) {
  if (t) {
    var r = "", i, a;
    return Array.isArray(t) ? (i = t[0], a = t[1]) : i = t, i && (r += za(i)), a && (r += za(a, !0)), r = r.trim(), r === "" ? null : r;
  }
  return String(e);
}
function Ot(e, t) {
  return t;
}
function nu(e, t, r) {
  for (var i = [], a = t.length, s, o = 0; o < a; o++) {
    let c = t[o];
    Sr(
      c,
      () => {
        if (s) {
          if (s.pending.delete(c), s.done.add(c), s.pending.size === 0) {
            var d = (
              /** @type {Set<EachOutroGroup>} */
              e.outrogroups
            );
            Ti(e, On(s.done)), d.delete(s), d.size === 0 && (e.outrogroups = null);
          }
        } else
          i.push(c);
      },
      !1
    );
  }
  if (i.length === a) {
    var f = r !== null && e.pending.size === 0;
    if (f) {
      var v = (
        /** @type {Element} */
        r
      ), _ = (
        /** @type {Element} */
        Ss(v)
      );
      sf(_), Wt(_, v), e.items.clear();
    }
    Ti(e, t, !f);
  } else {
    s = {
      pending: new Set(t),
      done: new Set(i)
    };
    for (const c of i)
      s.pending.delete(c);
    (e.outrogroups ??= /* @__PURE__ */ new Set()).add(s);
  }
}
function so(e) {
  var t = /* @__PURE__ */ new Set();
  for (const r of e.pending.values())
    for (const i of r)
      t.add(
        /** @type {EachItem} */
        e.items.get(i).e
      );
  return t;
}
function Ti(e, t, r = !0) {
  for (var i = e.pending.size > 0 ? so(e) : void 0, a = 0; a < t.length; a++) {
    var s = t[a];
    if (i?.has(s)) {
      s.f |= xe;
      const o = In();
      Bs(s, o), jt(s), s !== e.effect.last && (vt(e, s.prev, s.next), vt(e, e.effect.last, s), vt(e, s, null));
    } else
      ht(t[a], r);
  }
}
function iu(e, t) {
  if (e.outrogroups !== null) {
    for (const r of e.outrogroups)
      if (r.pending.has(t) || r.done.has(t)) return !0;
  }
  return !1;
}
var Ka = /* @__PURE__ */ new WeakMap(), Fa = {};
function Ua() {
  var e = Ka.get(Fa);
  if (e) return e;
  var t = xr();
  return Ka.set(Fa, t), t;
}
function Ze(e, t, r, i, a, s = null) {
  var o = e, f = /* @__PURE__ */ new Map(), v = (t & ss) !== 0;
  if (v) {
    var _ = (
      /** @type {Element} */
      e
    );
    o = /** @type {Text} */
    Wt(_, xr());
  }
  var c = null, d = /* @__PURE__ */ hs(() => {
    var T = r();
    return (
      /** @type {V[]} */
      Tr(T) ? T : T == null ? [] : On(T)
    );
  }), m = /* @__PURE__ */ new Map(), w = 0;
  function k(T) {
    if ((E.effect.f & Se) === 0 && (E.pending.delete(T), w !== 1)) {
      var X = n(d);
      E.fallback = c, au(E, X, o, t, i), c !== null && (X.length === 0 ? (c.f & xe) === 0 ? jt(c) : (c.f ^= xe, Fr(c, null, o)) : Sr(c, () => {
        c = null;
      })), p();
    }
  }
  function D(T) {
    E.pending.delete(T), (E.effect.f & Se) === 0 && p();
  }
  function p() {
    for (var T, X = E.effect.last; X !== null; ) {
      var Z = X.prev;
      if ((X.f & et) !== 0 && X !== c) {
        if ((X.f & xe) === 0) break;
        T ??= so(E), !T.has(X) && !iu(E, X) && ht(X);
      }
      X = Z;
    }
  }
  var S = qn(() => {
    for (var T = ++w === 1, X = (
      /** @type {V[]} */
      n(d)
    ), Z = X.length, _e = /* @__PURE__ */ new Set(), A = (
      /** @type {Batch} */
      he
    ), V = ws() || kr, $ = 0; $ < Z; $ += 1) {
      var ue = X[$], pe = i(ue, $), W = T ? null : f.get(pe);
      W ? (W.v && wi(W.v, ue), W.i && wi(W.i, $), V && A.unskip_effect(W.e)) : (W = su(
        f,
        T ? o : Ua(),
        ue,
        pe,
        $,
        a,
        t,
        r
      ), T || (W.e.f |= xe), V && A.unskip_new_effect(W.e), f.set(pe, W)), _e.add(pe);
    }
    if (Z === 0 && s && !c && (T ? c = Ut(() => s(o)) : (c = Ut(() => s(Ua())), c.f |= xe, V && A.unskip_new_effect(c))), V && c !== null && (Z === 0 ? A.unskip_effect(c) : A.skip_effect(c)), Z > _e.size && El(), !T || V) {
      if (m.set(A, _e), V) {
        if (f.size !== _e.size)
          for (const [Q, te] of f)
            _e.has(Q) || A.skip_effect(te.e);
        A.oncommit(k), A.ondiscard(D);
      } else if (k(A), A !== null && A.has_skipped_branches) {
        for (const Q of _e) {
          var me = f.get(Q);
          me !== void 0 && A.unskip_effect(me.e);
        }
        Z === 0 && c !== null && A.unskip_effect(c);
      }
    }
    n(d);
  }), E = { effect: S, flags: t, items: f, pending: m, outrogroups: null, fallback: c };
}
function Hr(e) {
  for (; e !== null && (e.f & et) === 0; )
    e = e.next;
  return e;
}
function au(e, t, r, i, a) {
  var s = (i & hl) !== 0, o = t.length, f = e.items, v = Hr(e.effect.first), _, c = null, d, m = [], w = [], k, D, p, S;
  if (s)
    for (S = 0; S < o; S += 1)
      k = t[S], D = a(k, S), p = /** @type {EachItem} */
      f.get(D).e, (p.f & xe) === 0 && (p.nodes?.a?.measure(), (d ??= /* @__PURE__ */ new Set()).add(p));
  for (S = 0; S < o; S += 1) {
    if (k = t[S], D = a(k, S), p = /** @type {EachItem} */
    f.get(D).e, e.outrogroups !== null)
      for (const pe of e.outrogroups)
        pe.pending.delete(p), pe.done.delete(p);
    if ((p.f & Be) !== 0 && (jt(p), s && (p.nodes?.a?.unfix(), (d ??= /* @__PURE__ */ new Set()).delete(p))), (p.f & xe) !== 0)
      if (p.f ^= xe, s && p.nodes?.a?.unfix(), p === v)
        Fr(p, null, r), jt(p);
      else {
        var E = c ? c.next : v;
        p === e.effect.last && (e.effect.last = p.prev), p.prev && (p.prev.next = p.next), p.next && (p.next.prev = p.prev), vt(e, c, p), vt(e, p, E), Fr(p, E, r), jt(p), c = p, m = [], w = [], v = Hr(c.next);
        continue;
      }
    if (p !== v) {
      if (_ !== void 0 && _.has(p)) {
        if (m.length < w.length) {
          var T = w[0], X;
          c = T.prev;
          var Z = m[0], _e = m[m.length - 1];
          for (X = 0; X < m.length; X += 1)
            Fr(m[X], T, r);
          for (X = 0; X < w.length; X += 1)
            _.delete(w[X]);
          vt(e, Z.prev, _e.next), vt(e, c, Z), vt(e, _e, T), v = T, c = _e, S -= 1, m = [], w = [];
        } else
          _.delete(p), Fr(p, v, r), vt(e, p.prev, p.next), vt(e, p, c === null ? e.effect.first : c.next), vt(e, c, p), c = p;
        continue;
      }
      for (m = [], w = []; v !== null && v !== p; )
        (_ ??= /* @__PURE__ */ new Set()).add(v), w.push(v), v = Hr(v.next);
      if (v === null)
        continue;
    }
    (p.f & xe) === 0 && m.push(p), c = p, v = Hr(p.next);
  }
  if (e.outrogroups !== null) {
    for (const pe of e.outrogroups)
      pe.pending.size === 0 && (Ti(e, On(pe.done)), e.outrogroups?.delete(pe));
    e.outrogroups.size === 0 && (e.outrogroups = null);
  }
  if (v !== null || _ !== void 0) {
    var A = [];
    if (_ !== void 0)
      for (p of _)
        (p.f & Be) === 0 && A.push(p);
    for (; v !== null; )
      (v.f & (Be | xe)) === 0 && v !== e.fallback && A.push(v), v = Hr(v.next);
    var V = A.length;
    if (V > 0) {
      var $ = (i & ss) !== 0 && o === 0 ? r : null;
      if (s) {
        for (S = 0; S < V; S += 1) {
          var ue = A[S].nodes?.a;
          ue?.measure(), ue?.capture_size();
        }
        for (S = 0; S < V; S += 1) A[S].nodes?.a?.set_position();
        for (S = 0; S < V; S += 1) A[S].nodes?.a?.set_transform();
      }
      nu(e, A, $);
    }
  }
  s && Mi(() => {
    if (d !== void 0)
      for (p of d)
        p.nodes?.a?.apply();
  });
}
function su(e, t, r, i, a, s, o, f) {
  var v = (o & vl) !== 0 ? (o & _l) === 0 ? /* @__PURE__ */ rf(r, !1, !1) : An(r) : null, _ = (o & dl) !== 0 ? An(a) : null;
  return {
    v,
    i: _,
    e: Ut(() => (s(t, v ?? r, _ ?? a, f), () => {
      e.delete(i);
    }))
  };
}
function Fr(e, t, r) {
  if (e.nodes)
    for (var i = e.nodes.start, a = e.nodes.end, s = t && (t.f & xe) === 0 ? (
      /** @type {EffectNodes} */
      t.nodes.start
    ) : r; i !== null; ) {
      var o = (
        /** @type {TemplateNode} */
        /* @__PURE__ */ rn(i)
      );
      if (Pn(s, i), i === a)
        return;
      i = o;
    }
}
function vt(e, t, r) {
  t === null ? e.effect.first = r : t.next = r, r === null ? e.effect.last = t : r.prev = t;
}
function Ke(e, t, r, i, a, s) {
  var o = (
    /** @type {any} */
    e[hi]
  );
  if (o !== r || o === void 0 || // for edge case of `class={undefined}`
  // custom renderers only deal in attributes, so rather than toggling individual classes
  // (which would mean editing the `class` attribute), always set the whole thing
  Ci) {
    var f = tu(r);
    f == null ? Bn(e, "class") : e.className = f, e[hi] = r;
  }
  return s;
}
function si(e, t = {}, r, i) {
  for (var a in r) {
    var s = r[a];
    t[a] !== s && (r[a] == null ? bf(
      /** @type {HTMLElement} */
      e,
      a
    ) : mf(
      /** @type {HTMLElement} */
      e,
      a,
      s,
      i
    ));
  }
}
function qr(e, t, r, i) {
  var a = (
    /** @type {any} */
    e[_i]
  );
  if (a !== t || Ci) {
    var s = ru(t, i);
    s == null ? Bn(e, "style") : wf(
      /** @type {HTMLElement} */
      e,
      s
    ), e[_i] = t;
  } else i && (Array.isArray(i) ? (si(e, r?.[0], i[0]), si(e, r?.[1], i[1], "important")) : si(e, r, i));
  return i;
}
function ou(e, t) {
  t ? _f(e, "selected") || ys(e, "selected", "") : Bn(e, "selected");
}
function lu(e, t) {
  var r = e.__defaultValue, i = e.multiple, a = i ? r ?? [] : null;
  if (!(i && !Tr(a))) {
    e.selectedIndex;
    for (var s of e.options) {
      var o = br(s);
      ou(
        s,
        i ? qs(
          /** @type {any[]} */
          a,
          o
        ) : gs(o, r)
      );
    }
  }
}
function oo(e, t, r = !1) {
  if (e.multiple) {
    if (t == null)
      return;
    if (!Tr(t))
      return xl();
    for (var i of e.options)
      i.selected = qs(t, br(i));
    return;
  }
  for (i of e.options) {
    var a = br(i);
    if (gs(a, t)) {
      e.size > 1 && !i.selected ? e.selectedIndex = i.index : i.selected = !0;
      return;
    }
  }
  (!r || t !== void 0) && (e.selectedIndex = -1);
}
function oi(e) {
  var t = new MutationObserver((r) => {
    r.every(fu) || ("__defaultValue" in e && lu(e), "__value" in e && oo(e, e.__value));
  });
  t.observe(e, {
    // Listen to option element changes
    childList: !0,
    subtree: !0,
    // because of <optgroup>
    // Listen to option element value attribute changes
    // (doesn't get notified of select value changes,
    // because that property is not reflected as an attribute)
    attributes: !0,
    attributeFilter: ["value"]
  }), Ms(() => {
    t.disconnect();
  });
}
function li(e, t, r = t) {
  var i = /* @__PURE__ */ new WeakSet(), a = !0;
  Pi(e, "change", (s) => {
    var o = s ? "[selected]" : ":checked", f;
    if (e.multiple)
      f = [].map.call(e.querySelectorAll(o), br);
    else {
      var v = e.querySelector(o) ?? // will fall back to first non-disabled option if no option is selected
      e.querySelector("option:not([disabled])");
      f = v && br(v);
    }
    r(f), e.__value = f, he !== null && i.add(he);
  }), Ds(() => {
    var s = t();
    if (e === document.activeElement && i.has(
      /** @type {Batch} */
      Ne
    )) {
      if (e.multiple && Tr(s))
        for (let f = 0; f < s.length; f++) s[f];
      return;
    }
    if (oo(e, s, a), a && s === void 0) {
      var o = e.querySelector(":checked");
      o !== null && (s = br(o), r(s));
    }
    e.__value = s, a = !1;
  });
}
function br(e) {
  return "__value" in e ? e.__value : e.value;
}
function fu(e) {
  if (
    /** @type {Element} */
    e.target.closest("selectedcontent") !== null
  )
    return !0;
  if (e.type === "childList") {
    var t = [...e.addedNodes, ...e.removedNodes];
    return t.length > 0 && t.every((r) => r.nodeName === "SELECTEDCONTENT");
  }
  return !1;
}
const uu = /* @__PURE__ */ Symbol("is custom element"), cu = /* @__PURE__ */ Symbol("is html");
function vu(e, t) {
  var r = Fi(e);
  r.value === (r.value = // treat null and undefined the same for the initial value
  t ?? void 0) || // Only skip when `value` is a string (e.g. `<input>` / `<textarea>`): numeric
  // getters like `progress.value` and `meter.value` return a clamped number (or `0`
  // when unset), so `element.value === value` can match even when the underlying
  // attribute is stale or missing.
  typeof t == "string" && /** @type {any} */
  e.value === t || vf(e, t);
}
function du(e, t) {
  var r = Fi(e);
  r.checked !== (r.checked = // treat null and undefined the same for the initial value
  t ?? void 0) && df(e, t);
}
function le(e, t, r, i) {
  var a = Fi(e), s = a[t];
  s !== (a[t] = r) && (r == null ? Bn(e, t) : typeof r != "string" && hu(e).has(t) ? e[t] = r : ys(e, t, r));
}
function Fi(e) {
  return (
    /** @type {Record<string | symbol, unknown>} **/
    /** @type {any} */
    e[as] ??= {
      [uu]: ks(e).includes("-"),
      [cu]: e.namespaceURI === yl
    }
  );
}
var ja = /* @__PURE__ */ new Map();
function hu(e) {
  var t = hf(e, "is"), r = t || ks(e), i = ja.get(r);
  if (i) return i;
  i = /* @__PURE__ */ new Set(), (!customElements || !(t || r.includes("-")) || customElements.get(t || r.toLowerCase())) && ja.set(r, i);
  for (var a, s = e, o = Element.prototype; o !== s; ) {
    a = nl(s);
    for (var f in a)
      a[f].set && // better safe than sorry, we don't want spread attributes to mess with HTML content
      f !== "innerHTML" && f !== "textContent" && f !== "innerText" && i.add(f);
    s = ts(s);
  }
  return i;
}
function Ni(e, t, r = t) {
  var i = /* @__PURE__ */ new WeakSet();
  Pi(e, "input", async (a) => {
    var s = a ? e.defaultValue : e.value;
    if (s = fi(e) ? ui(s) : s, r(s), he !== null && i.add(he), await it(), s !== (s = t())) {
      var o = e.selectionStart, f = e.selectionEnd, v = e.value.length;
      if (e.value = s ?? "", f !== null) {
        var _ = e.value.length;
        o === f && f === v && _ > v ? (e.selectionStart = _, e.selectionEnd = _) : (e.selectionStart = o, e.selectionEnd = Math.min(f, _));
      }
    }
  }), // If we are hydrating and the value has since changed,
  // then use the updated value from the input instead.
  // If defaultValue is set, then value == defaultValue
  // TODO Svelte 6: remove input.value check and set to empty string?
  Mr(t) == null && e.value && (r(fi(e) ? ui(e.value) : e.value), he !== null && i.add(he)), Ri(() => {
    var a = t();
    e === document.activeElement && i.has(
      /** @type {Batch} */
      Ne
    ) || fi(e) && a === ui(e.value) || e.type === "date" && !a && !e.value || a !== e.value && (e.value = a ?? "");
  });
}
function gn(e, t, r = t) {
  Pi(e, "change", (i) => {
    var a = i ? e.defaultChecked : e.checked;
    r(a);
  }), // If we are hydrating and the value has since changed,
  // then use the update value from the input instead.
  // If defaultChecked is set, then checked == defaultChecked
  Mr(t) == null && r(e.checked), Ri(() => {
    var i = t();
    e.checked = !!i;
  });
}
function fi(e) {
  var t = e.type;
  return t === "number" || t === "range";
}
function ui(e) {
  return e === "" ? null : +e;
}
function ci(e, t) {
  return e === t || e?.[ir] === t;
}
function kt(e = Ai(), t, r, i) {
  var a = (
    /** @type {ComponentContext} */
    je.r
  ), s = (
    /** @type {Effect} */
    ce
  );
  return Ds(() => {
    var o, f;
    return Ri(() => {
      o = f, f = [], Mr(() => {
        ci(r(...f), e) || (t(e, ...f), o && ci(r(...o), e) && t(null, ...o));
      });
    }), () => {
      let v = s;
      for (; v !== a && v.parent !== null && v.parent.f & Jr; )
        v = v.parent;
      const _ = () => {
        f && ci(r(...f), e) && t(null, ...f);
      }, c = v.teardown;
      v.teardown = () => {
        _(), c?.();
      };
    };
  }), e;
}
let mn = !1;
function _u(e) {
  var t = mn;
  try {
    return mn = !1, [e(), mn];
  } finally {
    mn = t;
  }
}
function Rn(e, t, r, i) {
  var a = !0, s = (r & ml) !== 0, o = (r & bl) !== 0, f = (
    /** @type {V} */
    i
  ), v = !0, _ = (
    /** @type {Derived<V> | undefined} */
    void 0
  ), c = () => o && a ? (_ ??= /* @__PURE__ */ Yr(
    /** @type {() => V} */
    i
  ), n(_)) : (v && (v = !1, f = o ? Mr(
    /** @type {() => V} */
    i
  ) : (
    /** @type {V} */
    i
  )), f);
  let d;
  if (s) {
    var m = ir in e || cl in e;
    d = yt(e, t)?.set ?? (m && t in e ? (T) => e[t] = T : void 0);
  }
  var w, k = !1;
  s ? [w, k] = _u(() => (
    /** @type {V} */
    e[t]
  )) : w = /** @type {V} */
  e[t], w === void 0 && i !== void 0 && (w = c(), d && (Dl(), d(w)));
  var D;
  if (D = () => {
    var T = (
      /** @type {V} */
      e[t]
    );
    return T === void 0 ? c() : (v = !0, T);
  }, (r & gl) === 0)
    return D;
  if (d) {
    var p = e.$$legacy;
    return (
      /** @type {() => V} */
      (function(T, X) {
        return arguments.length > 0 ? ((!X || p || k) && d(X ? D() : T), T) : D();
      })
    );
  }
  var S = ((r & pl) !== 0 ? Yr : hs)(D);
  s && n(S);
  var E = (
    /** @type {Effect} */
    ce
  );
  return (
    /** @type {() => V} */
    (function(T, X) {
      if (arguments.length > 0) {
        const Z = X ? n(S) : s ? xt(T) : T;
        return g(S, Z), f !== void 0 && (f = Z), T;
      }
      return (E.f & Se) !== 0 ? S.v : n(S);
    })
  );
}
function Ga(e) {
  je === null && Nl(), As(() => {
    const t = Mr(e);
    if (typeof t == "function") return (
      /** @type {() => void} */
      t
    );
  });
}
nf();
const pu = "5";
typeof window < "u" && ((globalThis.__svelte ??= {}).v ??= /* @__PURE__ */ new Set()).add(pu);
function gu(e, t) {
  const r = new Map(t.filter((o) => o.Connected).flatMap((o) => (o.Buffers ?? []).map((f) => [f.ID, f]))), i = [];
  let a = 0, s = !1;
  for (const o of e) for (const f of o.Buffers ?? []) {
    a += f.Muted ? f.Highlights : f.Unread;
    const v = f.Private && !f.Muted ? f.Unread : f.Highlights;
    v && (s = !0);
    const _ = r.get(f.ID);
    !_ || !o.Connected || _.Target !== f.Target || _.Muted !== f.Muted || _.Private !== f.Private || v > (_.Private && !_.Muted ? _.Unread : _.Highlights) && i.push({ network: o.ID, buffer: f.ID, label: o.Name + " / " + f.Name, private: f.Private });
  }
  return { total: a, hot: s, alerts: i };
}
const mu = ["base", "ink", "accent", "selection", "selected", "muted", "pink", "green", "amber", "blue", "purple", "cyan", "mode"];
function bu(e) {
  const t = document.documentElement.style;
  for (const o of mu)
    /^#[0-9a-f]{6}$/i.test(e[o]) && t.setProperty("--" + o, e[o]);
  const [r, i, a] = [1, 3, 5].map((o) => parseInt(e.base.slice(o, o + 2), 16)), s = r * 0.2126 + i * 0.7152 + a * 0.0722 > 128;
  t.colorScheme = s ? "light" : "dark", t.setProperty("--shade", s ? "96%" : "87%");
}
function wu(e, t, r) {
  document.title = (e ? "(" + e + (t ? "!" : "") + ") " : "") + "Irkki";
  let i = document.querySelector("link[rel=icon]");
  i || (i = document.createElement("link"), i.rel = "icon", document.head.append(i));
  const a = e ? '<circle cx="24" cy="8" r="7" stroke="' + r.base + '" stroke-width="2" fill="' + (t ? r.pink : r.amber) + '"/>' : "", s = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="' + r.base + '"/><path d="M6 9l7 7-7 7m10 0h9" fill="none" stroke="' + r.accent + '" stroke-width="3"/>' + a + "</svg>", o = "data:image/svg+xml," + encodeURIComponent(s);
  i.href !== o && (i.href = o);
}
const Ui = {
  density: "Compact",
  font: 14,
  timestamps: "Minutes",
  events: !0,
  typing: !0,
  previews: !1,
  remember: !0,
  buffers: 184,
  members: 150
};
function Wr(e, t, r) {
  return Math.min(r, Math.max(t, Math.round(e)));
}
function yu(e) {
  const t = { ...Ui };
  for (const r of ["events", "typing", "previews", "remember"])
    typeof e[r] == "boolean" && (t[r] = e[r]);
  return ["Compact", "Normal", "Relaxed"].includes(e.density ?? "") && (t.density = e.density), ["Off", "Minutes", "Seconds"].includes(e.timestamps ?? "") && (t.timestamps = e.timestamps), Number.isFinite(e.font) && (t.font = Wr(e.font, 12, 20)), Number.isFinite(e.buffers) && (t.buffers = Wr(e.buffers, 156, 360)), Number.isFinite(e.members) && (t.members = Wr(e.members, 106, 310)), t;
}
function ku() {
  try {
    return yu(JSON.parse(localStorage.getItem("irkki.display") ?? "{}"));
  } catch {
    return { ...Ui };
  }
}
function xu(e, t, r, i) {
  const a = e.findIndex((o) => o.buffer === t), s = a < 0 && r < 0 ? 0 : a;
  for (let o = 1; o <= e.length; o++) {
    const f = e[(s + r * o + e.length) % e.length];
    if (f.buffer !== t && (!i || f.unread || f.highlights)) return f;
  }
}
var Su = /* @__PURE__ */ N("<option> </option>"), Tu = /* @__PURE__ */ N("<small>Opening a preview contacts the image host and reveals your IP address.</small>"), Nu = /* @__PURE__ */ N("<small>Allow notifications in your browser settings first.</small>"), Eu = /* @__PURE__ */ N('<label>Desktop alerts in this tab<input type="checkbox"/></label> <!>', 1), Cu = /* @__PURE__ */ N('<dialog class="settings" aria-label="Web settings" closedby="any"><header>Web settings<button class="push" aria-label="Close settings">×</button></header> <label>Message density <select><option>Compact</option><option>Normal</option><option>Relaxed</option></select></label> <label>Chat font size <select></select></label> <label>Timestamps <select><option>Minutes</option><option>Seconds</option><option>Off</option></select></label> <label>Show joins, parts and quits<input type="checkbox"/></label> <label>Show typing indicators<input type="checkbox"/></label> <label>Restore buffer and position<input type="checkbox"/></label> <label>Offer image previews<input type="checkbox"/></label> <!> <!> <p>Alt + ← / → switches buffers. Add Shift to visit unread buffers. Ctrl or ⌘ + K opens search.</p> <div class="choices"><button>Reset display</button> <button class="accept">Done</button></div></dialog>');
function Mu(e, t) {
  Er(t, !0);
  let r = Rn(t, "prefs", 15), i;
  function a() {
    i.showModal();
  }
  var s = { open: a }, o = Cu(), f = G(o), v = b(G(f)), _ = b(f, 2), c = b(G(_));
  oi(c);
  var d = b(_, 2), m = b(G(d));
  Ze(m, 20, () => [12, 13, 14, 15, 16, 17, 18, 19, 20], Ot, (Q, te) => {
    var C = Su(), He = J(C), ge = {};
    P(() => {
      F(He, `${te ?? ""} px`), ge !== (ge = te) && (C.value = (C.__value = ge) ?? "");
    }), y(Q, C);
  }), oi(m);
  var w = b(d, 2), k = b(G(w));
  oi(k);
  var D = b(w, 2), p = b(G(D)), S = b(D, 2), E = b(G(S)), T = b(S, 2), X = b(G(T)), Z = b(T, 2), _e = b(G(Z)), A = b(Z, 2);
  {
    var V = (Q) => {
      var te = Tu();
      y(Q, te);
    };
    O(A, (Q) => {
      r().previews && Q(V);
    });
  }
  var $ = b(A, 2);
  {
    var ue = (Q) => {
      var te = Eu(), C = ye(te), He = b(G(C)), ge = b(C, 2);
      {
        var ur = (tt) => {
          var cr = Nu();
          y(tt, cr);
        };
        O(ge, (tt) => {
          Notification.permission === "denied" && tt(ur);
        });
      }
      P(() => du(He, t.notify)), H("change", He, (tt) => {
        tt.currentTarget.checked = t.notify, t.toggle();
      }), y(Q, te);
    };
    O($, (Q) => {
      t.supported && Q(ue);
    });
  }
  var pe = b($, 4), W = G(pe), me = b(W, 2);
  return kt(o, (Q) => i = Q, () => i), H("click", v, () => i.close()), li(c, () => r().density, (Q) => r(r().density = Q, !0)), li(m, () => r().font, (Q) => r(r().font = Q, !0)), li(k, () => r().timestamps, (Q) => r(r().timestamps = Q, !0)), gn(p, () => r().events, (Q) => r(r().events = Q, !0)), gn(E, () => r().typing, (Q) => r(r().typing = Q, !0)), gn(X, () => r().remember, (Q) => r(r().remember = Q, !0)), gn(_e, () => r().previews, (Q) => r(r().previews = Q, !0)), H("click", W, () => r({ ...Ui })), H("click", me, () => i.close()), y(e, o), Cr(s);
}
Ar(["click", "change"]);
var Au = /* @__PURE__ */ N('<button title="Drag to resize. Double-click to reset."></button>');
function Wa(e, t) {
  Er(t, !0);
  let r = Rn(t, "width", 15), i = Rn(t, "left", 3, !1), a = 0, s = 0;
  function o(v) {
    r(i() ? Wr(v, 156, 360) : Wr(v, 106, 310));
  }
  var f = Au();
  P(() => {
    Ke(f, 1, Xe({ divider: !0, left: i() })), le(f, "aria-label", i() ? "Resize buffer list" : "Resize member list");
  }), H("pointerdown", f, (v) => {
    v.button === 0 && (v.currentTarget.setPointerCapture(v.pointerId), a = v.clientX, s = r());
  }), H("pointermove", f, (v) => {
    v.currentTarget.hasPointerCapture(v.pointerId) && v.buttons && o(s + (i() ? 1 : -1) * (v.clientX - a));
  }), H("keydown", f, (v) => {
    (v.key === "ArrowLeft" || v.key === "ArrowRight") && (v.preventDefault(), o(r() + (v.key === "ArrowRight" === i() ? 8 : -8)));
  }), H("dblclick", f, () => o(i() ? 184 : 150)), y(e, f), Cr();
}
Ar(["pointerdown", "pointermove", "keydown", "dblclick"]);
function Iu(e) {
  if (/[\p{Cc}\u2028\u2029]/u.test(e)) return { kind: "error", error: "Send one line at a time." };
  const t = e.trimStart();
  if (!t.startsWith("/")) return { kind: "text", body: e };
  const [, r, i = ""] = /^\/(\S*)(?:\s+([\s\S]*))?$/.exec(t), a = r.toLowerCase(), s = i.trim(), o = /^[a-zA-Z_\[\]{}^~][a-zA-Z0-9_\[\]{}^~-]{0,63}$/, f = /^[#&][a-zA-Z0-9._+~-]{1,63}$/;
  switch (a) {
    case "join":
      return f.test(s) ? { kind: a, name: s } : { kind: "error", error: "Usage: /join #channel" };
    case "part":
      return !s || f.test(s) ? { kind: a, name: s } : { kind: "error", error: "Usage: /part [#channel]" };
    case "nick":
    case "query":
    case "whois":
      return o.test(s) ? { kind: a, name: s } : { kind: "error", error: "Usage: /" + a + " nickname" };
    case "me":
      return s && !s.startsWith("/") ? { kind: a, body: i } : { kind: "error", error: "Usage: /me action" };
    case "msg": {
      const v = /^(\S+)\s+(.+)$/u.exec(i);
      return v && o.test(v[1]) && v[2].trim() && !v[2].trimStart().startsWith("/") ? { kind: a, name: v[1], body: v[2] } : { kind: "error", error: "Usage: /msg nickname message" };
    }
    default:
      return { kind: "error", error: "Available commands: /join, /part, /query, /me, /nick, /whois, /msg" };
  }
}
function Ja(e, t) {
  const r = e.toLowerCase();
  if (r === t || r.replace(/^[#&@]/, "") === t) return 0;
  let i = 0, a = 0;
  for (const s of t) {
    const o = r.indexOf(s, i);
    if (o < 0) return 1 / 0;
    a += o - i, i = o + s.length;
  }
  return 1 + a;
}
function Du(e, t) {
  const r = t.trim().toLowerCase().split(/\s+/).filter(Boolean);
  return r.length ? e.map((i) => ({
    item: i,
    rank: r.reduce((a, s) => a + Math.min(Ja(i.label, s), Ja(i.server, s) + 5), 0)
  })).filter((i) => Number.isFinite(i.rank)).sort((i, a) => i.rank - a.rank).map((i) => i.item) : e;
}
var Lu = /* @__PURE__ */ N("<b> </b>"), Ru = /* @__PURE__ */ N('<button role="option" tabindex="-1"><span> </span> <!> <small class="push"> </small></button>'), Ou = /* @__PURE__ */ N("<p>No matching buffers</p>"), Pu = /* @__PURE__ */ N('<dialog aria-label="Switch buffer" class="switcher"><header>Switch buffer<button class="push" aria-label="Close switcher">×</button></header> <input role="combobox" aria-label="Find buffer" placeholder="Channel, nickname or network" aria-expanded="true" aria-controls="destinations" autocomplete="off"/> <div id="destinations" role="listbox" aria-label="Buffers"></div></dialog>');
function Bu(e, t) {
  Er(t, !0);
  let r, i, a = /* @__PURE__ */ Y(""), s = /* @__PURE__ */ Y(0), o = /* @__PURE__ */ se(() => Du(t.items, n(a))), f = /* @__PURE__ */ se(() => Math.min(n(s), n(o).length - 1));
  async function v() {
    g(a, ""), g(s, Math.max(0, t.items.findIndex((E) => E.buffer === t.current)), !0), r.showModal(), await it(), i.focus(), _();
  }
  function _() {
    r.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" });
  }
  function c(E) {
    E && (r.close(), t.select(E));
  }
  async function d(E) {
    E.isComposing || (E.key === "Enter" ? (E.preventDefault(), c(n(o)[n(f)])) : n(o).length && ["ArrowDown", "ArrowUp"].includes(E.key) && (E.preventDefault(), g(s, (n(f) + (E.key === "ArrowDown" ? 1 : -1) + n(o).length) % n(o).length), await it(), _()));
  }
  var m = { open: v }, w = Pu(), k = G(w), D = b(G(k)), p = b(k, 2);
  kt(p, (E) => i = E, () => i);
  var S = b(p, 2);
  return Ze(
    S,
    23,
    () => n(o),
    (E) => E.buffer,
    (E, T, X) => {
      var Z = Ru(), _e = G(Z), A = J(_e, !0), V = b(_e, 2);
      {
        var $ = (W) => {
          var me = Lu(), Q = J(me);
          P(() => F(Q, `${n(T).unread ?? ""}${n(T).highlights ? "!" : ""}`)), y(W, me);
        };
        O(V, (W) => {
          n(T).unread && W($);
        });
      }
      var ue = b(V, 2), pe = J(ue, !0);
      P(() => {
        le(Z, "id", "dest-" + n(X)), le(Z, "aria-selected", n(X) === n(f)), F(A, n(T).label), F(pe, n(T).server);
      }), H("click", Z, () => c(n(T))), y(E, Z);
    },
    (E) => {
      var T = Ou();
      y(E, T);
    }
  ), kt(w, (E) => r = E, () => r), P(() => le(p, "aria-activedescendant", n(f) >= 0 ? "dest-" + n(f) : void 0)), H("click", D, () => r.close()), H("input", p, async () => {
    g(s, 0), await it(), _();
  }), H("keydown", p, d), Ni(p, () => n(a), (E) => g(a, E)), y(e, w), Cr(m);
}
Ar(["click", "input", "keydown"]);
function Hu(e, t) {
  e.sent.at(-1)?.text !== t.text && (e.sent.push({ text: t.text }), e.sent.length > 50 && e.sent.shift());
  const i = e.pending;
  return lo(e), i;
}
function lo(e) {
  e.index = e.sent.length, e.pending = void 0;
}
function qu(e, t, r) {
  if (r === -1 && e.index > 0)
    return e.pending ??= { text: t.text }, e.index--, e.sent[e.index];
  if (!e.pending || r === -1) return;
  if (r === 1 && ++e.index < e.sent.length) return e.sent[e.index];
  const i = e.pending;
  return lo(e), i;
}
function Va(e, t, r, i) {
  const a = e.slice(0, t).match(/\S+$/u)?.[0];
  if (!a) return;
  const s = a.startsWith("@");
  if (!s && !i) return;
  const o = a.slice(s ? 1 : 0).toLowerCase(), f = e.slice(0, t - a.length), v = e.slice(t).replace(/^\S+/u, ""), _ = (!f && !s ? ":" : "") + (v ? "" : " "), c = /* @__PURE__ */ new Set(), d = [];
  for (const { Nick: m } of r) {
    const w = m.toLowerCase();
    !w.startsWith(o) || c.has(w) || !m || /[\s\p{Cc}]/u.test(m) || f.length + Number(s) + m.length + _.length + v.length > 4096 || (c.add(w), d.push(m));
  }
  if (d.length)
    return d.sort((m, w) => m.localeCompare(w, void 0, { sensitivity: "base" })), { text: e, caret: t, names: d, before: f + (s ? "@" : ""), suffix: _, after: v };
}
function zu(e, t) {
  const r = e.before + e.names[t] + e.suffix;
  return { text: r + e.after, caret: r.length };
}
var Ku = /* @__PURE__ */ N('<button type="button" tabindex="-1"> </button>'), Fu = /* @__PURE__ */ N('<div class="suggestions" role="group" aria-label="Nickname suggestions"></div>'), Uu = /* @__PURE__ */ N('<div class="suggestions history" role="group" aria-label="Sent messages"><button type="button" aria-label="Older sent message">↑</button> <small> </small> <button type="button" aria-label="Newer sent message">↓</button> <button type="button" class="push">Restore draft</button></div>'), ju = /* @__PURE__ */ N('<button type="button" aria-label="Sent messages" title="Recall sent messages"><svg viewBox="0 0 24 24"><path d="M3 4v6h6M3 10a9 9 0 1 1 2 8M12 7v5l3 2"></path></svg></button>'), Gu = /* @__PURE__ */ N('<label class="prompt" for="message"><bdi> </bdi> &gt;</label> <input id="message" aria-label="Message" autocomplete="off" maxlength="4096" title="Tab completes a nickname. Up and Down browse sent messages. Escape restores your draft."/> <!>', 1);
function Wu(e, t) {
  Er(t, !0);
  let r = Rn(t, "draft", 15), i, a = /* @__PURE__ */ Y(void 0), s = /* @__PURE__ */ Y(-1), o = /* @__PURE__ */ se(() => Math.max(0, n(s) - 2)), f = !1;
  function v() {
    g(a, void 0), g(s, -1);
  }
  function _() {
    r(r().error = "", !0), r(r().confirm = 0, !0), r(r().uncertain = !1, !0);
  }
  function c(A) {
    _(), f = !1, r(r().text = i.value, !0), v(), A.isComposing || g(a, Va(i.value, i.selectionStart, t.members, !1));
  }
  async function d(A, V = A.length) {
    r(r().text = A, !0), await it(), i?.isConnected && i.value === A && i.setSelectionRange(V, V);
  }
  function m(A, V = !1) {
    if (!n(a) || t.sending) return;
    const $ = zu(n(a), A);
    _(), g(s, A, !0), d($.text, $.caret), (V || n(a).names.length === 1) && v(), i.focus();
  }
  function w(A) {
    if (t.sending || A.isComposing || A.ctrlKey || A.metaKey || A.altKey) return;
    const V = A.key;
    if (V === "Escape" && n(a)) {
      A.preventDefault(), A.stopPropagation(), n(s) >= 0 && d(n(a).text, n(a).caret), v(), f = !0;
      return;
    }
    if (V === "Tab" && !f && i.selectionStart === i.selectionEnd && !r().uncertain && !r().confirm) {
      if (g(a, n(a) ?? Va(i.value, i.selectionStart, t.members, !0)), !n(a)) return;
      A.preventDefault();
      const $ = n(a).names.length;
      m(A.shiftKey ? n(s) <= 0 ? $ - 1 : n(s) - 1 : (n(s) + 1) % $);
      return;
    }
    V !== "Shift" && (v(), f = !1, !(A.shiftKey || r().uncertain || r().confirm || i.selectionStart !== i.selectionEnd) && (V !== "ArrowUp" && V !== "ArrowDown" && V !== "Escape" || k(V === "Escape" ? "restore" : V === "ArrowUp" ? -1 : 1) && (A.preventDefault(), A.stopPropagation())));
  }
  function k(A) {
    if (t.sending || r().uncertain || r().confirm) return !1;
    const V = qu(r().history, r(), A);
    return V ? (v(), r(r().error = "", !0), d(V.text), i.focus(), !0) : !1;
  }
  var D = Gu(), p = ye(D), S = G(p), E = J(S, !0), T = b(p, 2);
  kt(T, (A) => i = A, () => i);
  var X = b(T, 2);
  {
    var Z = (A) => {
      var V = Fu();
      Ze(V, 21, () => n(a).names.slice(n(o), n(o) + 6), Ot, ($, ue, pe, W) => {
        var me = Ku(), Q = J(me, !0);
        P(() => {
          le(me, "aria-pressed", n(s) === pe + n(o)), F(Q, n(ue));
        }), H("pointerdown", me, (te) => te.preventDefault()), H("click", me, () => m(pe + n(o), !0)), y($, me);
      }), y(A, V);
    }, _e = (A) => {
      var V = Kt(), $ = ye(V);
      {
        var ue = (W) => {
          var me = Uu(), Q = G(me), te = b(Q, 2), C = J(te), He = b(te, 2), ge = b(He, 2);
          P(() => {
            Q.disabled = t.sending || !r().history.index, F(C, `${r().history.index + 1} / ${r().history.sent.length ?? ""}`), He.disabled = t.sending, ge.disabled = t.sending;
          }), H("click", Q, () => k(-1)), H("click", He, () => k(1)), H("click", ge, () => k("restore")), y(W, me);
        }, pe = (W) => {
          var me = ju();
          P(() => me.disabled = t.sending), H("click", me, () => k(-1)), y(W, me);
        };
        O($, (W) => {
          r().history.pending ? W(ue) : W(pe, -1);
        });
      }
      y(A, V);
    };
    O(X, (A) => {
      n(a) && !t.sending ? A(Z) : r().history.sent.length && !r().uncertain && !r().confirm && A(_e, 1);
    });
  }
  P(() => {
    le(p, "title", t.nick), F(E, t.nick), vu(T, r().text), T.readOnly = t.sending, le(T, "placeholder", "Message " + t.name);
  }), H("keydown", T, w), H("input", T, c), H("click", T, v), Le("blur", T, v), Le("paste", T, (A) => {
    /[\r\n]/.test(A.clipboardData?.getData("text") ?? "") && (A.preventDefault(), r(r().error = "Paste one line at a time.", !0));
  }), y(e, D), Cr();
}
Ar(["keydown", "input", "click", "pointerdown"]);
var Ju = /* @__PURE__ */ N("<small>Image unavailable</small>"), Vu = /* @__PURE__ */ N('<img class="inline-image" alt="Linked preview" referrerpolicy="no-referrer" decoding="async"/>'), Yu = /* @__PURE__ */ N('<button class="preview"> </button> <!>', 1);
function Xu(e, t) {
  let r = /* @__PURE__ */ Y(!1), i = /* @__PURE__ */ Y(!1);
  var a = Yu(), s = ye(a), o = J(s, !0), f = b(s, 2);
  {
    var v = (_) => {
      var c = Kt(), d = ye(c);
      {
        var m = (k) => {
          var D = Ju();
          y(k, D);
        }, w = (k) => {
          var D = Vu();
          P(() => le(D, "src", t.href)), Le("error", D, () => g(i, !0)), y(k, D);
        };
        O(d, (k) => {
          n(i) ? k(m) : k(w, -1);
        });
      }
      y(_, c);
    };
    O(f, (_) => {
      n(r) && _(v);
    });
  }
  P(() => {
    le(s, "aria-expanded", n(r)), F(o, n(r) ? "Hide image" : "Preview");
  }), H("click", s, () => {
    g(i, !1), g(r, !n(r));
  }), y(e, a);
}
Ar(["click"]);
function Ya(e, t) {
  const r = t ?? [{ Text: e }];
  if (!/https?:\/\//i.test(e)) return r;
  const i = [];
  let a = 0, s = 0, o = 0;
  function f(v, _) {
    for (; a < v && s < r.length; ) {
      const c = r[s], d = o + c.Text.length;
      _ && i.push({ ...c, Text: c.Text.slice(a - o, v - o) }), a = Math.min(v, d), a === d && (o = d, s++);
    }
  }
  for (const v of e.matchAll(/(?:^|[\s(<['"])(https?:\/\/[^\s<>"']+)/gi)) {
    const _ = v[1];
    let c = _.replace(/[.,!?:;]+$/, "");
    if (c.endsWith(")") && !c.includes("(") && (c = c.slice(0, -1)), c.endsWith("]") && !c.includes("[") && (c = c.slice(0, -1)), /[\\\p{Cc}\p{Cf}]/u.test(c)) continue;
    let d;
    try {
      d = new URL(c);
    } catch {
      continue;
    }
    if (!d.hostname || d.username || d.password) continue;
    const m = v.index + v[0].length - _.length;
    f(m, !0), i.push({ Text: c, href: d.href }), f(m + c.length, !1);
  }
  return f(e.length, !0), i;
}
function Zu(e) {
  try {
    const t = new URL(e);
    return t.protocol === "https:" && !t.username && !t.password && /\.(avif|gif|jpe?g|png|webp)$/i.test(t.pathname);
  } catch {
    return !1;
  }
}
function ji(e) {
  return e.Nick ? e.Text.slice(e.Nick.length + 3) : e.Text;
}
const Qu = new Intl.DateTimeFormat([], { dateStyle: "medium" });
function $u(e, t) {
  const r = [], i = e.map((s) => {
    const o = new Date(s.At), f = ji(s), v = /[\u2500-\u259f]/u.test(f), _ = !/https?:\/\//i.test(f) && (/^[\s|_\\/=~+.*:#-]{3,}$/.test(f) || (f.match(/[|_\\/]/g)?.length ?? 0) >= 3), c = s.Runs?.some((m) => m.BG), d = !!s.Art || v || _ || !f.trim() || c && / {2}/.test(f) || / {4}/.test(f);
    return { time: o, date: Qu.format(o), candidate: d, art: !!s.Art };
  }), a = (s, o) => !t && !e[s].Source && !!e[o] && !e[s].Mode && !e[o].Mode && e[s].Nick === e[o].Nick && i[s].date === i[o].date;
  for (let s = 0; s < e.length; s++) {
    const o = e[s], { time: f, date: v, candidate: _ } = i[s], c = a(s, s - 1), d = a(s, s + 1), m = i[s].art || _ && (c && i[s - 1].candidate || d && i[s + 1].candidate) || c && d && i[s - 1].art && i[s + 1].art, w = r.at(-1);
    m && c && w?.art ? (w.rows.push(o), w.highlight ||= o.Highlight) : r.push({ time: f, date: v, first: o, rows: [o], art: m, highlight: o.Highlight });
  }
  return r;
}
function ec(e) {
  const t = e.charCodeAt(0), r = "var(--ink-cell)", i = (a, s) => "linear-gradient(to " + a + ", " + r + " " + s * 12.5 + "%, transparent 0)";
  if (e === "▀") return i("bottom", 4);
  if (t >= 9601 && t <= 9608) return i("top", t - 9600);
  if (t >= 9609 && t <= 9615) return i("right", 9616 - t);
  if (e === "▐") return i("left", 4);
  if (e === "▔") return i("bottom", 1);
  if (e === "▕") return i("left", 1);
  if (t >= 9617 && t <= 9619) {
    const a = "color-mix(in srgb, " + r + " " + (t - 9616) * 25 + "%, transparent)";
    return "linear-gradient(" + a + "," + a + ")";
  }
  if (t >= 9622 && t <= 9631) {
    const a = [4, 8, 1, 13, 9, 7, 11, 2, 6, 14][t - 9622];
    return [1, 2, 4, 8].flatMap((s, o) => a & s ? ["linear-gradient(" + r + "," + r + ") " + (o % 2 ? "right" : "left") + " " + (o < 2 ? "top" : "bottom") + " / 50% 50% no-repeat"] : []).join(",");
  }
}
function tc(e) {
  const t = [];
  for (const r of e.Runs ?? [{ Text: ji(e) }]) {
    const i = r.Text.replace(/[\u200b\ufeff]/g, "").replaceAll("	", "    ");
    for (const [a] of i.matchAll(/([▀-█░-▓])\1*|[▉-▐▔-▟]|[^▀-▟]+/gu)) {
      const s = ec(a[0]), o = r.ArtBG ?? r.BG ?? "transparent";
      t.push({
        run: r,
        text: a,
        width: Array.from(a).length,
        painted: !!s,
        background: s ? s + " " + o : o
      });
    }
  }
  return t;
}
var rc = /* @__PURE__ */ N('<button class="veil" aria-label="Close panel"></button>'), Xa = /* @__PURE__ */ N("<b> </b>"), nc = /* @__PURE__ */ N('<b class="count hot"> </b>'), ic = /* @__PURE__ */ N("<small>offline</small>"), ac = /* @__PURE__ */ N('<button class="add" title="Join channel">+</button>'), sc = /* @__PURE__ */ N('<button class="network server"><span class="label"> </span> <!></button>'), oc = /* @__PURE__ */ N('<button><span class="label"> </span> <!></button>'), lc = /* @__PURE__ */ N("<!> <!>", 1), fc = /* @__PURE__ */ N('<small class="empty"> </small>'), uc = /* @__PURE__ */ N('<div class="network-row"><button class="network"><span class="label"> </span> <!> <!></button> <!></div> <!>', 1), cc = /* @__PURE__ */ N('<button class="bell" aria-label="Desktop notifications"><svg viewBox="0 0 24 24"><path d="M5 10a7 7 0 0 1 14 0v4l2 3H3l2-3zM10 21h4"></path></svg></button>'), vc = /* @__PURE__ */ N('<button id="topic" aria-label="Channel topic"><span> </span></button>'), dc = /* @__PURE__ */ N('<button title="Members" aria-label="Members"><svg viewBox="0 0 24 24"><path d="M15 20v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M12 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0M16 4q6 3 0 6M18 14q4 1 4 6"></path></svg></button>'), hc = /* @__PURE__ */ N('<button title="Join channel" aria-label="Join channel">+</button>'), _c = /* @__PURE__ */ N('<!> <button title="Leave channel" aria-label="Leave channel"><svg viewBox="0 0 24 24"><path d="M5 5l14 14M19 5L5 19"></path></svg></button>', 1), pc = /* @__PURE__ */ N('<a target="_blank" rel="noopener noreferrer"> </a>'), gc = /* @__PURE__ */ N('<div class="expanded-topic body"></div>'), mc = /* @__PURE__ */ N('<div class="note" role="status"> <button aria-label="Dismiss">×</button></div>'), bc = /* @__PURE__ */ N('<div id="search"><input type="search" placeholder="Search recent messages" aria-label="Search recent messages"/> <small> </small><button>Close</button></div>'), wc = /* @__PURE__ */ N('<button class="older"> </button>'), yc = /* @__PURE__ */ N('<div class="date"> </div>'), kc = /* @__PURE__ */ N('<div id="unread" role="separator" aria-label="Unread messages">New messages</div>'), xc = /* @__PURE__ */ N("<time> </time>"), Sc = /* @__PURE__ */ N('<button aria-haspopup="dialog"> </button>'), Tc = /* @__PURE__ */ N('<b class="nick"> </b>'), Nc = /* @__PURE__ */ N('<button class="source"> </button>'), Za = /* @__PURE__ */ N("<span> </span>"), Ec = /* @__PURE__ */ N('<div class="row"></div>'), Cc = /* @__PURE__ */ N('<div class="body art"></div>'), Mc = /* @__PURE__ */ N('<a target="_blank" rel="noopener noreferrer"> </a><!>', 1), Ac = /* @__PURE__ */ N('<div class="body"></div>'), Ic = /* @__PURE__ */ N("<!> <!> <div><!> <!> <!> <!></div>", 1), Dc = /* @__PURE__ */ N('<div class="notice"><!></div>'), Lc = /* @__PURE__ */ N('<button class="latest">Latest ↓</button>'), Rc = /* @__PURE__ */ N('<small class="typing" role="status"> </small>'), Oc = /* @__PURE__ */ N('<p class="feedback" role="alert"> </p>'), Pc = /* @__PURE__ */ Wf('<svg viewBox="0 0 24 24"><path d="M21 3L3 10l8 3 3 8zM11 13L21 3"></path></svg>'), Bc = /* @__PURE__ */ N('<!> <form class="composer"><!> <button class="send"><!></button></form>', 1), Hc = /* @__PURE__ */ N('<small class="push"> </small>'), qc = /* @__PURE__ */ N("<footer><small> </small> <!></footer>"), zc = /* @__PURE__ */ N('<button aria-haspopup="dialog"><b> </b><span> </span></button>'), Kc = /* @__PURE__ */ N("<small>No members listed</small>"), Fc = /* @__PURE__ */ N('<aside id="right"><!> <header>Members <small> </small><button class="push" aria-label="Close members">×</button></header> <section id="roster"></section></aside>'), Uc = /* @__PURE__ */ N('<label>Channel name<input required="" maxlength="64" autocomplete="off" placeholder="#channel"/></label>'), jc = /* @__PURE__ */ N("<p>This also leaves the channel in your terminal.</p>"), Gc = /* @__PURE__ */ N("<p>This starts a new unencrypted conversation visible in your terminal and all signed-in browsers.</p>"), Qa = /* @__PURE__ */ N('<p role="alert"> </p>'), Wc = /* @__PURE__ */ N('<form><h2 id="operation-title"> </h2> <p> </p> <!> <!> <div class="choices"><button type="button">Cancel</button> <button class="accept"> </button></div></form>'), Jc = /* @__PURE__ */ N('<p role="status">Waiting for reply…</p>'), Vc = /* @__PURE__ */ N("<pre> </pre>"), Yc = /* @__PURE__ */ N("<button>Message</button>"), Xc = /* @__PURE__ */ N("<button>Mention</button> <button>WHOIS</button> <!>", 1), $a = /* @__PURE__ */ N("<button> </button>"), Zc = /* @__PURE__ */ N('<div class="actions modes"></div>'), Qc = /* @__PURE__ */ N('<!> <!> <div class="actions"><!> <!></div> <!>', 1), $c = /* @__PURE__ */ N("<small> </small> <!>", 1), ev = /* @__PURE__ */ N("<p>Buffer changed. Select the nickname again.</p>"), tv = /* @__PURE__ */ N('<!> <aside id="left"><!> <header id="brand"><svg viewBox="0 0 24 24"><path d="M5 3h14q3 0 3 3v10q0 3-3 3h-9l-6 3v-3q-2 0-2-3V6q0-3 3-3Z M6 8l3 3-3 3m6 0h5"></path></svg> irkki <button class="switch" aria-label="Switch buffer" title="Switch buffer (Ctrl+K)"><svg viewBox="0 0 24 24"><circle cx="10" cy="10" r="7"></circle><path d="M15 15l6 6"></path></svg></button> <small class="push" role="status"><i></i> </small></header> <nav aria-label="Networks"><button><span class="label">@ Highlights</span> <!></button> <!></nav> <footer><div><small>Session</small><code> </code></div> <button class="push" aria-label="Web settings" title="Web settings"><svg viewBox="0 0 24 24"><path d="M3 6h4m4 0h10M3 12h10m4 0h4M3 18h4m4 0h10"></path><circle cx="9" cy="6" r="2"></circle><circle cx="15" cy="12" r="2"></circle><circle cx="9" cy="18" r="2"></circle></svg></button> <!> <form method="post" action="/logout"><button title="Sign out" aria-label="Sign out"><svg viewBox="0 0 24 24"><path d="M10 4H4v16h6M9 12h12m-5-5 5 5-5 5"></path></svg></button></form></footer></aside> <main><header><button id="menu" aria-label="Networks"><svg viewBox="0 0 24 24"><path d="M3 5h18M3 12h18M3 19h18"></path></svg></button> <strong> </strong> <!> <button class="push" title="Search messages" aria-label="Search messages"><svg viewBox="0 0 24 24"><path d="M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 0 1 15 0M16 16l5 5"></path></svg></button> <!> <!></header> <!> <!> <!> <section id="log" aria-label="Messages"><!> <!></section> <!> <!> <!></main> <!> <dialog aria-labelledby="operation-title"><!></dialog> <!> <!> <dialog class="person" closedby="any" aria-label="Nickname actions"><header> <button class="push" aria-label="Close nickname actions">×</button></header> <!></dialog>', 1);
function rv(e, t) {
  Er(t, !0);
  let r = /* @__PURE__ */ Y([]), i = /* @__PURE__ */ Y(0), a = /* @__PURE__ */ Y(0);
  const s = typeof Notification < "u";
  let o = /* @__PURE__ */ Y(!1), f;
  function v() {
    f?.close(), f = void 0;
  }
  async function _() {
    if (n(o)) {
      g(o, !1), v();
      return;
    }
    try {
      g(o, await Notification.requestPermission() === "granted"), n(o) || g(Ee, "Notifications are off. Allow notifications in your browser settings to enable them.");
    } catch {
      g(Ee, "This browser cannot show desktop notifications.");
    }
  }
  function c(l) {
    const { total: u, hot: h, alerts: x } = gu(l.Networks ?? [], n(r));
    if (bu(l.Theme), wu(u, h, l.Theme), h || v(), !n(o) || !x.length || document.hasFocus() && !document.hidden) return;
    const M = x[0];
    try {
      v(), f = new Notification(M.private ? "Irkki · Private message" : "Irkki · Highlight", {
        body: x.length > 1 ? "Activity in " + x.length + " buffers" : M.label,
        tag: "irkki-activity"
      }), f.onclick = () => {
        if (Z) return;
        window.focus();
        const L = n(Ir).find((K) => K.network === M.network && K.buffer === M.buffer);
        L && !document.querySelector("dialog[open]") && Fn(L), v();
      };
    } catch {
      g(o, !1), g(Ee, "Desktop notifications unavailable. Check your browser settings.");
    }
  }
  let d = /* @__PURE__ */ Y("Connecting…"), m = /* @__PURE__ */ Y(!1), w = /* @__PURE__ */ Y(window.innerWidth > 920), k = /* @__PURE__ */ Y(!1), D = /* @__PURE__ */ Y(""), p, S = /* @__PURE__ */ Y(void 0), E = /* @__PURE__ */ Y(0), T = !1, X = !1, Z = !1, _e, A, V, $ = /* @__PURE__ */ Y(!0), ue = /* @__PURE__ */ Y(/* @__PURE__ */ new Set()), pe, W = /* @__PURE__ */ Y(xt(ku()));
  As(() => {
    const l = JSON.stringify(n(W));
    it().then(() => {
      n($) && p && !n(k) && (p.scrollTop = p.scrollHeight);
    });
    try {
      localStorage.setItem("irkki.display", l);
    } catch {
    }
  });
  let me = /* @__PURE__ */ se(() => new Intl.DateTimeFormat([], {
    hour: "2-digit",
    minute: "2-digit",
    second: n(W).timestamps === "Seconds" ? "2-digit" : void 0,
    hourCycle: "h23"
  }));
  function Q(l) {
    let u = 0;
    for (const h of l) u = u * 31 + h.charCodeAt(0) >>> 0;
    return "c" + u % 6;
  }
  let te = /* @__PURE__ */ se(() => n(r).find((l) => l.ID === n(i))), C = /* @__PURE__ */ se(() => n(te)?.Buffers?.find((l) => l.ID === n(a))), He = /* @__PURE__ */ se(() => n(C)?.Members ?? []), ge = /* @__PURE__ */ Y(!1), ur = /* @__PURE__ */ Y([]), tt = /* @__PURE__ */ Y(!1), cr, Ir = /* @__PURE__ */ se(() => n(r).flatMap((l) => (l.Buffers ?? []).map((u) => ({
    network: l.ID,
    buffer: u.ID,
    label: (u.Private ? "@" : "") + (u.Label || u.Name),
    server: l.Name + (u.Server ? " / " + u.Server : ""),
    unread: Wi(u),
    highlights: u.Highlights
  })))), nn = /* @__PURE__ */ se(() => n(Ir).reduce((l, u) => l + u.highlights, 0)), fo = /* @__PURE__ */ se(() => [
    ...n(Ir),
    {
      network: 0,
      buffer: 0,
      label: "@ Highlights",
      server: "All networks",
      unread: n(nn),
      highlights: n(nn)
    }
  ]);
  function Fn(l) {
    const u = n(r).find((h) => h.ID === l.network)?.Buffers?.find((h) => h.ID === l.buffer)?.Group;
    n(ue).has(l.network) && sn(l.network), u && n(ue).has(u) && sn(u), dr(), It(l.network, l.buffer, !0), it().then(() => document.getElementById("message")?.focus());
  }
  let Pt = /* @__PURE__ */ Y(/* @__PURE__ */ new Set());
  function an(l) {
    return n(i) + "/" + n(C)?.Group + "/" + l.toLowerCase();
  }
  function Gi(l) {
    return (n(W).events || !l.Membership) && !n(Pt).has(an(l.Nick ?? ""));
  }
  let uo = /* @__PURE__ */ se(() => {
    if (!n(ge)) return (n(C)?.Lines ?? []).filter(Gi);
    const l = [];
    for (const { Network: u, Buffer: h, Line: x } of n(ur)) {
      const M = n(r).find((K) => K.ID === u), L = M?.Buffers?.find((K) => K.ID === h);
      !M || !L || n(Pt).has(u + "/" + L.Group + "/" + (x.Nick ?? "").toLowerCase()) || l.push({
        ...x,
        Source: {
          network: u,
          buffer: h,
          label: M.Name + " / " + L.Name
        }
      });
    }
    return l;
  }), Un = /* @__PURE__ */ se(() => n(uo).filter((l) => l.Text.toLowerCase().includes(n(D).toLowerCase()))), Yt = /* @__PURE__ */ se(() => $u(n(Un), !!n(D))), co = /* @__PURE__ */ se(() => {
    const l = n(C)?.UnreadDepth ?? 0;
    if (n(k) || !l || !n(C)?.Lines) return -1;
    const u = n(C).Lines.slice(-l).find(Gi);
    return u ? n(Yt).findIndex((h) => h.rows.includes(u)) : -1;
  });
  function sn(l) {
    n(ue).has(l) ? n(ue).delete(l) : n(ue).add(l), g(ue, new Set(n(ue)));
  }
  function vo(l) {
    const u = /* @__PURE__ */ new Map();
    for (const h of l.Buffers ?? [])
      u.has(h.Group) || u.set(h.Group, []), u.get(h.Group).push(h);
    return Array.from(u.values());
  }
  function Wi(l) {
    return l.Muted ? l.Highlights : l.Unread;
  }
  function jn() {
    const l = p.getBoundingClientRect().top, u = p.getElementsByClassName("msg");
    for (let h = 0; h < u.length; h++) {
      const x = u[h].getBoundingClientRect().top - l;
      if (x >= 0 && x < p.clientHeight && n(Yt)[h])
        return { line: n(Yt)[h].first, offset: x };
    }
  }
  function Ji(l) {
    if (!l) return;
    const { line: u, offset: h } = l, x = n(Yt).findIndex((L) => L.first.At === u.At && L.first.Text === u.Text), M = p.getElementsByClassName("msg")[x];
    M && (p.scrollTop += M.getBoundingClientRect().top - p.getBoundingClientRect().top - h);
  }
  let Xt, Dr = /* @__PURE__ */ Y(xt({})), qe = /* @__PURE__ */ se(() => n(Dr)[n(a)]), lt = /* @__PURE__ */ Y(!1), _t, pt = /* @__PURE__ */ Y(0), Ve = 0, rt = /* @__PURE__ */ Y(100), Bt = /* @__PURE__ */ Y(!1), Lr = /* @__PURE__ */ se(() => !!n(C)?.Target && n(d) === "Live");
  const Vi = "Delivery uncertain. Check the channel before sending again.", ho = {
    op: "Grant operator status to",
    deop: "Remove operator status from",
    voice: "Give voice to",
    devoice: "Remove voice from",
    kick: "Kick"
  };
  let Zt, Ie = /* @__PURE__ */ Y(void 0), Yi = /* @__PURE__ */ Y(""), ft = /* @__PURE__ */ Y(""), Ye = /* @__PURE__ */ Y(!1), Ee = /* @__PURE__ */ Y(""), Qt, Re, Oe = /* @__PURE__ */ Y(""), Xi = /* @__PURE__ */ Y(0), Gn = /* @__PURE__ */ Y(0), Rr = /* @__PURE__ */ Y(xt([])), Wn = /* @__PURE__ */ se(() => n(a) === n(Xi) && n(C)?.Target === n(Gn)), vr = /* @__PURE__ */ se(() => n(He).find((l) => l.Nick === n(Oe))), _o = /* @__PURE__ */ se(() => n(vr) && n(Oe) !== n(C)?.OwnNick && n(He).some((l) => l.Nick === n(C)?.OwnNick && /[~&@]/.test(l.Prefix)));
  function Jn(l) {
    return n(te)?.Buffers?.find((u) => u.Private && u.Name.toLowerCase() === l.toLowerCase());
  }
  let on;
  function ln() {
    if (!Re?.open || !on?.isConnected) return;
    const l = on.getBoundingClientRect(), { width: u, height: h } = Re.getBoundingClientRect(), x = 6, M = 8, L = l.left - x - u, K = l.right + x;
    let ee = L, I = l.top;
    L < M && (K + u <= window.innerWidth - M ? ee = K : (ee = l.left, I = l.bottom + x + h <= window.innerHeight - M ? l.bottom + x : l.top - x - h)), Re.style.left = Math.max(M, Math.min(ee, window.innerWidth - u - M)) + "px", Re.style.top = Math.max(M, Math.min(I, window.innerHeight - h - M)) + "px";
  }
  function Or(l, u) {
    on = u, Re.classList.toggle("anchored", !!u), Re.style.removeProperty("left"), Re.style.removeProperty("top"), g(Oe, l, !0), g(Xi, n(a), !0), g(Gn, n(C)?.Target ?? 0, !0), g(Rr, [], !0), g(ft, ""), Re.showModal(), it().then(ln);
  }
  function po() {
    !n(qe) || !n(Wn) || /[\s\p{Cc}]/u.test(n(Oe)) || n(Oe).startsWith("/") || (n(qe).text = n(qe).text ? n(qe).text.trimEnd() + " " + n(Oe) + " " : n(Oe) + ": ", n(qe).error = "", Re.close(), dr(), it().then(() => document.getElementById("message")?.focus()));
  }
  function go() {
    const l = an(n(Oe));
    n(Pt).delete(l) || n(Pt).add(l), g(Pt, new Set(n(Pt))), Re.close();
  }
  function Vn(l) {
    if (!n(Wn) || !n(te) || !n(C)) return;
    if (l === "whois")
      return g(Rr, [], !0), $t({
        Kind: l,
        Network: n(i),
        Buffer: n(a),
        Target: n(Gn),
        Name: n(Oe)
      });
    Re.close();
    const u = Jn(n(Oe));
    if (l === "query" && u) return It(n(i), u.ID, !0);
    fn(l, n(te), n(C), n(Oe));
  }
  async function fn(l, u, h, x = "") {
    g(
      Ie,
      {
        Kind: l,
        Network: u.ID,
        Buffer: h?.ID ?? 0,
        Target: h?.Target ?? u.JoinTarget,
        Name: x
      },
      !0
    ), g(Yi, h ? u.Name + " / " + h.Name : u.Name, !0), g(ft, ""), await it(), Zt.showModal(), Zt.querySelector("input")?.focus();
  }
  function Yn(l, u) {
    return fetch("/api/v1/" + l, {
      method: "POST",
      signal: AbortSignal.timeout(12e3),
      headers: {
        "Content-Type": "application/json",
        "X-Irkki-Session": t.session,
        "Idempotency-Key": crypto.randomUUID()
      },
      body: JSON.stringify(u)
    });
  }
  async function $t(l, u) {
    if (n(lt) || n(Ye) || n(d) !== "Live") return;
    g(Ye, !0), g(ft, g(Ee, ""), !0);
    const h = { ...l }, x = u?.text;
    try {
      if (await Pr, Z) return;
      const M = await Yn("action", h);
      if (M.status === 401) return hr();
      if (!M.ok) {
        g(
          ft,
          M.status === 409 && l.Kind === "query" ? "This conversation is unavailable. Existing or protected chats stay in the terminal." : await M.text(),
          !0
        ), Ge();
        return;
      }
      if (u && u.text === x && Xn(u), l.Kind === "whois") {
        g(Rr, await M.json(), !0);
        return;
      }
      l.Kind === "nick" && g(Ee, "Requested nickname " + l.Name + "."), Zt.close(), dr(), (l.Kind === "query" || l.Kind === "join") && (Qt = h, l.Kind === "join" && g(Ee, "Requested " + h.Name + ". Waiting for the server…"), window.setTimeout(
        () => {
          Qt === h && (Qt = void 0, g(Ee, "No conversation opened. Check the terminal for a server response."));
        },
        15e3
      )), Ge();
    } catch {
      g(ft, "No confirmation received. Check the terminal before trying again.");
    } finally {
      !Zt.open && !Re.open && n(ft) && g(Ee, n(ft), !0), g(Ye, !1), gt && Ge();
    }
  }
  function Xn(l, u = !1) {
    const h = l.history, x = u ? h.pending : Hu(h, l);
    h.index = h.sent.length, h.pending = void 0, l.text = x?.text ?? "", l.error = "", l.uncertain = !1, l.confirm = 0;
  }
  async function mo(l) {
    if (l.preventDefault(), !n(Lr) || n(lt) || n(Ye) || !n(C) || !n(qe)?.text.trim()) return;
    const u = n(qe);
    if (!n(te)) return;
    const h = Iu(u.text);
    if (u.error = "", h.kind === "error") {
      u.error = h.error;
      return;
    }
    let x = n(C), M = "";
    const L = {
      Network: n(i),
      Buffer: n(a),
      Target: n(C).Target
    };
    switch (h.kind) {
      case "join":
        return $t(
          {
            ...L,
            Kind: "join",
            Name: h.name,
            ...n(te).JoinTarget ? { Buffer: 0, Target: n(te).JoinTarget } : {}
          },
          u
        );
      case "part": {
        const I = h.name ? n(te).Buffers?.find((q) => q.Group === n(C)?.Group && (q.Label || q.Name).toLowerCase() === h.name.toLowerCase()) : n(C);
        if (!I?.Target || I.Private) {
          u.error = "Choose a joined channel on this server.";
          return;
        }
        return window.confirm("Leave " + I.Name + " on " + n(te).Name + " in the browser and terminal?") ? $t(
          {
            ...L,
            Kind: "part",
            Name: "",
            Buffer: I.ID,
            Target: I.Target
          },
          u
        ) : void 0;
      }
      case "whois":
        return Or(h.name), $t({ ...L, Kind: "whois", Name: h.name }, u);
      case "nick":
        return $t({ ...L, Kind: "nick", Name: h.name }, u);
      case "query":
      case "msg": {
        const I = Jn(h.name);
        if (I) {
          if (h.kind === "query") {
            Xn(u), It(n(i), I.ID, !0);
            return;
          }
          x = I;
        } else {
          const q = n(He).find((R) => R.Nick.toLowerCase() === h.name.toLowerCase());
          if (!q || !n(te).CanQuery || q.Nick === n(C).OwnNick) {
            u.error = "Choose another member of this direct IRC channel or an open private chat.";
            return;
          }
          if (M = q.Nick, u.confirm !== n(C).Target && !window.confirm("Open an unencrypted chat with " + M + " on " + n(te).Name + (h.kind === "msg" ? " and send this message" : "") + "? It will be visible in the terminal and all signed-in browsers.")) return;
          if (h.kind === "query") return $t({ ...L, Kind: "query", Name: M }, u);
        }
        break;
      }
    }
    if (!("body" in h)) return;
    const K = x.Target;
    if (!K) {
      u.error = "Conversation unavailable.";
      return;
    }
    if (u.confirm && u.confirm !== K) {
      u.confirm = 0, u.error = "Channel changed. Check the destination before sending.";
      return;
    }
    if (u.uncertain && !window.confirm("The previous message may have arrived. Send it again?")) return;
    const ee = {
      Network: n(i),
      Buffer: x.ID,
      Target: K,
      Text: h.body,
      Peer: M,
      Action: h.kind === "me",
      Confirmed: u.confirm === K
    };
    g(lt, !0);
    try {
      if (await Pr, Z) return;
      const I = await Yn("send", ee);
      if (I.status === 401) return hr();
      I.status === 204 ? (Xn(u, h.kind === "msg"), h.kind === "msg" && g(Ee, "Sent to " + h.name + "."), n(a) === ee.Buffer && (g($, !0), p.scrollTop = p.scrollHeight), Ge()) : (u.confirm = I.status === 422 ? K : 0, u.uncertain = I.status >= 500, u.error = u.uncertain ? Vi : await I.text(), I.status === 409 && Ge());
    } catch {
      u.uncertain = !0, u.error = Vi;
    } finally {
      g(lt, !1), gt && Ge();
    }
  }
  function bo() {
    n(Bt) || !n(C) || (gt = !1, g(Bt, !0), g($, !1), n(C).HasOlder && n(rt) < 1e3 ? g(rt, n(rt) + 100) : (Ve = n(C).Target, g(pt, Math.min(2e3, n(pt) + 100), !0), g(rt, 1e3)), Ge());
  }
  let Zn = 0;
  function Qn() {
    Z || Date.now() - Zn < 6e4 || (Zn = Date.now(), fetch("/api/v1/activity", { method: "POST" }).then((l) => {
      l.status === 401 && hr();
    }).catch(() => {
      Zn = 0;
    }));
  }
  let gt = !1, Pr;
  async function wo(l, u, h) {
    try {
      const x = await Yn("action", {
        Kind: "read",
        Network: l,
        Buffer: u,
        Target: h,
        Name: ""
      });
      if (x.status === 401) return hr();
      !x.ok && x.status !== 409 && n(a) === u && g(Ee, "Could not update the read marker.");
    } catch {
      n(a) === u && g(Ee, "Could not update the read marker.");
    } finally {
      Pr = void 0, Z || Ge();
    }
  }
  let At;
  function yo() {
    try {
      if (!n(W).remember || Z || !n(C) && !n(ge)) return;
      const l = n(k) ? Xt : n($) ? void 0 : jn(), u = {
        network: n(i),
        buffer: n(a),
        at: l?.line.At,
        offset: l?.offset,
        size: n(rt),
        saved: n(pt),
        target: Ve,
        highlights: n(ge)
      };
      sessionStorage.setItem("irkki.position." + t.session, JSON.stringify(u));
    } catch {
    }
  }
  function ko() {
    try {
      const l = "irkki.position." + t.session, u = sessionStorage.getItem(l);
      if (sessionStorage.removeItem(l), !u || !n(W).remember) return !1;
      const h = JSON.parse(u);
      return !n(Ir).find((M) => M.network === h.network && M.buffer === h.buffer) && !h.highlights ? !1 : (It(h.highlights ? 0 : h.network, h.highlights ? 0 : h.buffer), h.at && Number.isFinite(h.offset) && (At = h, g(rt, Number.isInteger(h.size) ? Math.min(1e3, Math.max(100, h.size)) : 100, !0), Number.isSafeInteger(h.target) && h.target > 0 && Number.isInteger(h.saved) && h.saved > 0 && (Ve = h.target, g(pt, Math.min(h.saved, 2e3), !0))), !0);
    } catch {
      return !1;
    }
  }
  function xo(l) {
    if (!l.Source) return;
    const { network: u, buffer: h } = l.Source;
    It(u, h), g(rt, 1e3), At = {
      network: u,
      buffer: h,
      at: l.At,
      text: l.Text,
      offset: p.clientHeight / 3,
      size: n(rt),
      saved: 0,
      target: 0,
      highlights: !1
    }, Ge();
  }
  function It(l, u, h = !1) {
    At = void 0, g(ge, u === 0), g(tt, !1), g(ur, []), Xt = void 0, gt = h, Qt = void 0, g(Ee, ""), g(i, l, !0), g(a, u, !0), g(rt, 100), _t = void 0, g(pt, Ve = 0, !0), g(Bt, !1), n(Dr)[u] ??= {
      history: { sent: [], index: 0 },
      text: "",
      error: "",
      confirm: 0,
      uncertain: !1
    }, g(m, g(k, !1), !0), g(D, ""), g($, !0), Ge();
  }
  function dr() {
    g(m, !1), window.innerWidth <= 920 && g(w, !1);
  }
  async function $n() {
    gt = !1, !n(k) && !n($) && (Xt = jn()), g(k, !n(k)), g(D, ""), await it(), n(k) ? n(S)?.focus() : (n($) ? p.scrollTop = p.scrollHeight : Ji(Xt), Xt = void 0);
  }
  function un() {
    Xt = void 0, Z = !0, g(ur, []), v(), clearTimeout(A), clearTimeout(V), _e?.close(), _t = void 0, g(Dr, {}, !0), g(r, []);
  }
  function hr() {
    un(), location.replace("/");
  }
  async function Ge() {
    if (T = !0, !(X || Z)) {
      X = !0;
      try {
        for (; T && !Z; ) {
          T = !1;
          const l = n(i), u = n(a), h = n(rt), x = n(pt), M = n(ge), L = _t && _t.target === Ve && _t.count === x ? _t : void 0, K = n(ge) ? "?highlights=1" : u ? "?network=" + l + "&buffer=" + u + "&limit=" + h + (x && !L ? "&saved=" + x + "&target=" + Ve : "") : "", ee = await fetch("/api/v1/state" + K, { cache: "no-store", signal: AbortSignal.timeout(1e4) });
          if (ee.status === 401) return hr();
          if (!ee.ok) throw Error();
          if (ee.headers.get("X-Irkki-Session") !== t.session) return hr();
          const I = await ee.json();
          if (Z || M !== n(ge) || l !== n(i) || u !== n(a) || h !== n(rt) || x !== n(pt)) continue;
          const q = I.Networks?.find((j) => j.ID === l)?.Buffers?.find((j) => j.ID === u);
          if (x && q && q.Target === Ve && !q.HistoryError) {
            const j = JSON.stringify(I.Theme);
            if (L) {
              if (L.before !== q.Lines?.[0]?.At || L.theme !== j || !q.HasSaved) {
                _t = void 0, T = !0;
                continue;
              }
              q.Lines = L.lines.concat(q.Lines ?? []), q.HasSaved = L.more;
            } else {
              const de = q.SavedLines ?? 0;
              _t = {
                target: Ve,
                count: x,
                before: q.Lines?.[de]?.At,
                theme: j,
                lines: q.Lines?.slice(0, de) ?? [],
                more: q.HasSaved
              };
            }
          } else _t = void 0;
          const R = n(Bt), U = p.scrollHeight, ve = p.scrollTop, Ce = !n($) && !n(k) && !gt && !R ? jn() : void 0;
          if (g(Bt, !1), c(I), g(E, I.Revision, !0), g(r, I.Networks ?? []), g(ur, I.Mentions ?? []), Ve && n(C)?.Target !== Ve && g(pt, Ve = 0, !0), n(C)?.HistoryError ? (g(pt, Ve = 0, !0), g(Ee, "Could not load saved history. Try again.")) : R && x && n(C)?.Target === Ve && !_t?.lines.length && g(Ee, "No saved messages for this channel."), Qt) {
            const j = Qt, de = n(r).find((re) => re.ID === j.Network), ae = de?.Buffers?.find((re) => re.ID === j.Buffer), Te = de?.Buffers?.find((re) => re.Private === (j.Kind === "query") && re.Group === (ae?.Group ?? 0) && (re.Label || re.Name).toLowerCase() === j.Name.toLowerCase());
            if (Te) {
              It(j.Network, Te.ID);
              continue;
            }
          }
          const Me = n(r).find((j) => j.Buffers?.length);
          if (!u && !n(ge) && Me) {
            if (ko()) continue;
            It(Me.ID, Me.Buffers[0].ID);
            continue;
          }
          const nt = n($) && !n(k);
          if (await it(), At && At.buffer === n(a) && At.network === n(i)) {
            const j = At;
            At = void 0;
            const de = n(Yt).findIndex((Te) => Te.rows.some((re) => re.At === j.at && (!j.text || j.text === re.Text))), ae = p.getElementsByClassName("msg")[de];
            ae ? (p.scrollTop += ae.getBoundingClientRect().top - p.getBoundingClientRect().top - (j.offset ?? 0), g($, p.scrollHeight - p.clientHeight - p.scrollTop <= 2)) : p.scrollTop = p.scrollHeight;
          } else R ? p.scrollTop = ve + Math.max(0, p.scrollHeight - U) : nt && p ? p.scrollTop = p.scrollHeight : Ji(Ce);
          gt && l === n(i) && u === n(a) && !Pr && !n(lt) && !n(Ye) && (gt = !1, n(C)?.ReadTarget && nt && document.hasFocus() && !document.hidden && p.scrollHeight - p.clientHeight - p.scrollTop <= 2 && (Pr = wo(l, u, n(C).ReadTarget))), g(d, _e?.readyState === WebSocket.OPEN ? "Live" : "Reconnecting…", !0);
        }
      } catch {
        Xt = void 0, gt = g(Bt, !1), g(d, "Reconnecting…"), g(r, []), g(E, 0), Z || window.setTimeout(Ge, 3e3);
      } finally {
        X = !1;
      }
    }
  }
  function Zi() {
    if (Z) return;
    const l = new URL("/api/v1/live", location.href);
    l.protocol = location.protocol === "https:" ? "wss:" : "ws:", _e = new WebSocket(l), _e.onmessage = (u) => {
      clearTimeout(V), V = window.setTimeout(() => _e.close(), 35e3), g(d, "Live"), Number(u.data) !== n(E) && Ge();
    }, _e.onclose = () => {
      Z || (gt = !1, g(d, "Reconnecting…"), clearTimeout(V), g(r, []), g(E, 0), Ge(), A = window.setTimeout(Zi, 3e3));
    };
  }
  Ga(() => {
    const l = new ResizeObserver(() => {
      n($) && !n(k) && !At && (p.scrollTop = p.scrollHeight);
    });
    l.observe(p);
    const u = new ResizeObserver(ln);
    return u.observe(Re), window.addEventListener("resize", ln), () => {
      l.disconnect(), u.disconnect(), window.removeEventListener("resize", ln);
    };
  }), Ga(() => (Zi(), Ge(), un));
  var Qi = tv();
  Le("focus", Rt, v), Le("pointerdown", Rt, Qn), Le("wheel", Rt, Qn), Le("keydown", Rt, (l) => {
    if (Qn(), (l.ctrlKey || l.metaKey) && l.key.toLowerCase() === "k" && (l.preventDefault(), document.querySelector("dialog[open]") || cr.open()), !document.querySelector("dialog[open]")) {
      if (l.altKey && !l.ctrlKey && !l.metaKey && !l.isComposing && ["ArrowLeft", "ArrowRight"].includes(l.key)) {
        l.preventDefault();
        const u = xu(n(Ir), n(a), l.key === "ArrowRight" ? 1 : -1, l.shiftKey);
        u ? Fn(u) : l.shiftKey && g(Ee, "No other unread buffers.");
      }
      l.key === "Escape" && (dr(), g(tt, !1), n(k) && $n());
    }
  }), Le("pagehide", Rt, () => {
    yo(), un();
  }), Le("pageshow", Rt, (l) => {
    l.persisted && location.reload();
  }), Le("resize", Rt, () => {
    g(w, window.innerWidth > 920), g(m, !1);
  });
  var $i = ye(Qi);
  {
    var So = (l) => {
      var u = rc();
      H("click", u, dr), y(l, u);
    };
    O($i, (l) => {
      (n(m) || n(w) && !n(ge) && !n(C)?.Private) && l(So);
    });
  }
  var cn = b($i, 2);
  let ea;
  var ta = G(cn);
  Wa(ta, {
    left: !0,
    get width() {
      return n(W).buffers;
    },
    set width(l) {
      n(W).buffers = l;
    }
  });
  var ra = b(ta, 2), na = b(G(ra), 2), To = b(na, 2), ia = G(To), No = b(ia, 1, !0), aa = b(ra, 2);
  {
    const l = (u, h = rs) => {
      const x = /* @__PURE__ */ se(() => h().reduce((I, q) => I + Wi(q), 0)), M = /* @__PURE__ */ se(() => h().some((I) => I.Highlights > 0));
      var L = Kt(), K = ye(L);
      {
        var ee = (I) => {
          var q = Xa(), R = J(q);
          P(() => {
            Ke(q, 1, Xe({ count: !0, hot: n(M) })), F(R, `${n(x) ?? ""}${n(M) ? "!" : ""}`);
          }), y(I, q);
        };
        O(K, (I) => {
          (n(x) || n(M)) && I(ee);
        });
      }
      y(u, L);
    };
    var Br = G(aa), Eo = b(G(Br), 2);
    {
      var Co = (u) => {
        var h = nc(), x = J(h);
        P(() => F(x, `${n(nn) ?? ""}!`)), y(u, h);
      };
      O(Eo, (u) => {
        n(nn) && u(Co);
      });
    }
    var Mo = b(Br, 2);
    Ze(Mo, 17, () => n(r), (u) => u.ID, (u, h) => {
      var x = uc(), M = ye(x), L = G(M), K = G(L), ee = J(K, !0), I = b(K, 2);
      {
        var q = (ae) => {
          var Te = ic();
          y(ae, Te);
        };
        O(I, (ae) => {
          n(h).Connected || ae(q);
        });
      }
      var R = b(I, 2);
      {
        var U = (ae) => {
          l(ae, () => n(h).Buffers ?? []);
        }, ve = /* @__PURE__ */ se(() => n(ue).has(n(h).ID));
        O(R, (ae) => {
          n(ve) && ae(U);
        });
      }
      var Ce = b(L, 2);
      {
        var Me = (ae) => {
          var Te = ac();
          P(() => le(Te, "aria-label", "Join channel on " + n(h).Name)), H("click", Te, () => fn("join", n(h), void 0, "#")), y(ae, Te);
        };
        O(Ce, (ae) => {
          n(h).JoinTarget && ae(Me);
        });
      }
      var nt = b(M, 2);
      {
        var j = (ae) => {
          var Te = Kt(), re = ye(Te);
          Ze(
            re,
            17,
            () => vo(n(h)),
            (B) => B[0].Group,
            (B, z) => {
              const ie = /* @__PURE__ */ se(() => n(z)[0].Group);
              var ne = lc(), We = ye(ne);
              {
                var tr = (De) => {
                  var Je = sc(), Ht = G(Je), rr = J(Ht, !0), ze = b(Ht, 2);
                  {
                    var mt = (bt) => {
                      l(bt, () => n(z));
                    }, qt = /* @__PURE__ */ se(() => n(ue).has(n(ie)));
                    O(ze, (bt) => {
                      n(qt) && bt(mt);
                    });
                  }
                  P(
                    (bt) => {
                      le(Je, "aria-expanded", bt), F(rr, n(z)[0].Server);
                    },
                    [() => !n(ue).has(n(ie))]
                  ), H("click", Je, () => sn(n(ie))), y(De, Je);
                };
                O(We, (De) => {
                  n(ie) && De(tr);
                });
              }
              var Ae = b(We, 2);
              {
                var ut = (De) => {
                  var Je = Kt(), Ht = ye(Je);
                  Ze(Ht, 17, () => n(z), (rr) => rr.ID, (rr, ze) => {
                    var mt = oc(), qt = G(mt), bt = J(qt), ri = b(qt, 2);
                    l(ri, () => [n(ze)]), P(() => {
                      Ke(mt, 1, Xe({
                        channel: !0,
                        nested: !!n(ie),
                        active: n(a) === n(ze).ID,
                        flagged: n(ze).Highlights > 0,
                        muted: n(ze).Muted
                      })), le(mt, "aria-current", n(a) === n(ze).ID ? "page" : void 0), le(mt, "title", n(ze).Name + (n(ze).Muted ? " · muted" : "")), F(bt, `${(n(ze).Label || n(ze).Name) ?? ""}${n(ze).Muted ? " · muted" : ""}`);
                    }), H("click", mt, () => It(n(h).ID, n(ze).ID, !0)), y(rr, mt);
                  }), y(De, Je);
                }, ct = /* @__PURE__ */ se(() => !n(ue).has(n(ie)));
                O(Ae, (De) => {
                  n(ct) && De(ut);
                });
              }
              y(B, ne);
            },
            (B) => {
              var z = fc(), ie = J(z, !0);
              P(() => F(ie, n(h).Connected ? "No visible channels" : "Offline")), y(B, z);
            }
          ), y(ae, Te);
        }, de = /* @__PURE__ */ se(() => !n(ue).has(n(h).ID));
        O(nt, (ae) => {
          n(de) && ae(j);
        });
      }
      P(
        (ae) => {
          le(L, "aria-expanded", ae), F(ee, n(h).Name);
        },
        [() => !n(ue).has(n(h).ID)]
      ), H("click", L, () => sn(n(h).ID)), y(u, x);
    }), P(() => {
      Ke(Br, 1, Xe({ highlights: !0, active: n(ge) })), le(Br, "aria-current", n(ge) ? "page" : void 0);
    }), H("click", Br, () => {
      dr(), It(0, 0);
    });
  }
  var Ao = b(aa, 2), ei = G(Ao), Io = b(G(ei)), Do = J(Io, !0), sa = b(ei, 2), oa = b(sa, 2);
  {
    var Lo = (l) => {
      var u = cc();
      P(() => {
        le(u, "title", n(o) ? "Disable notifications" : "Enable highlight and private message notifications"), le(u, "aria-pressed", n(o));
      }), H("click", u, _), y(l, u);
    };
    O(oa, (l) => {
      s && l(Lo);
    });
  }
  var la = b(oa, 2), fa = b(cn, 2), ua = G(fa), ca = G(ua), va = b(ca, 2), Ro = J(va), da = b(va, 2);
  {
    var Oo = (l) => {
      var u = vc(), h = G(u), x = J(h, !0);
      P(() => {
        le(u, "aria-expanded", n(tt)), le(u, "title", n(C).Topic), F(x, n(C).Topic);
      }), H("click", u, () => g(tt, !n(tt))), y(l, u);
    };
    O(da, (l) => {
      n(C)?.Topic && l(Oo);
    });
  }
  var ti = b(da, 2), ha = b(ti, 2);
  {
    var Po = (l) => {
      var u = dc();
      P(() => le(u, "aria-pressed", n(w))), H("click", u, () => g(w, !n(w))), y(l, u);
    };
    O(ha, (l) => {
      !n(ge) && !n(C)?.Private && l(Po);
    });
  }
  var Bo = b(ha, 2);
  {
    var Ho = (l) => {
      var u = _c(), h = ye(u);
      {
        var x = (L) => {
          var K = hc();
          H("click", K, () => n(te) && fn("join", n(te), n(C), "#")), y(L, K);
        };
        O(h, (L) => {
          n(te).JoinTarget || L(x);
        });
      }
      var M = b(h, 2);
      H("click", M, () => n(te) && fn("part", n(te), n(C))), y(l, u);
    };
    O(Bo, (l) => {
      n(te) && n(C) && n(Lr) && !n(C).Private && l(Ho);
    });
  }
  var _a = b(ua, 2);
  {
    var qo = (l) => {
      var u = gc();
      Ze(u, 21, () => Ya(n(C).Topic), Ot, (h, x) => {
        var M = Kt(), L = ye(M);
        {
          var K = (I) => {
            var q = pc(), R = J(q, !0);
            P(() => {
              le(q, "href", n(x).href), F(R, n(x).Text);
            }), y(I, q);
          }, ee = (I) => {
            var q = Dt();
            P(() => F(q, n(x).Text)), y(I, q);
          };
          O(L, (I) => {
            n(x).href ? I(K) : I(ee, -1);
          });
        }
        y(h, M);
      }), y(l, u);
    };
    O(_a, (l) => {
      n(tt) && n(C)?.Topic && l(qo);
    });
  }
  var pa = b(_a, 2);
  {
    var zo = (l) => {
      var u = mc(), h = G(u), x = b(h);
      P(() => F(h, n(Ee))), H("click", x, () => {
        g(Ee, ""), Qt = void 0;
      }), y(l, u);
    };
    O(pa, (l) => {
      n(Ee) && l(zo);
    });
  }
  var ga = b(pa, 2);
  {
    var Ko = (l) => {
      var u = bc(), h = G(u);
      kt(h, (K) => g(S, K), () => n(S));
      var x = b(h, 2), M = J(x), L = b(x);
      P(() => F(M, `${n(Un).length ?? ""} matches`)), Ni(h, () => n(D), (K) => g(D, K)), H("click", L, $n), y(l, u);
    };
    O(ga, (l) => {
      n(k) && l(Ko);
    });
  }
  var er = b(ga, 2);
  let ma;
  var ba = G(er);
  {
    var Fo = (l) => {
      var u = wc(), h = J(u, !0);
      P(() => {
        u.disabled = n(Bt), F(h, n(Bt) ? "Loading…" : "Load older messages");
      }), H("click", u, bo), y(l, u);
    };
    O(ba, (l) => {
      n(C) && (n(C).HasOlder && n(rt) < 1e3 || n(C).HasSaved && n(pt) < 2e3) && l(Fo);
    });
  }
  var Uo = b(ba, 2);
  Ze(
    Uo,
    17,
    () => n(Yt),
    Ot,
    (l, u, h) => {
      const x = /* @__PURE__ */ se(() => n(u).first.Nick ?? "");
      var M = Ic(), L = ye(M);
      {
        var K = (B) => {
          var z = yc(), ie = J(z, !0);
          P(() => F(ie, n(u).date)), y(B, z);
        };
        O(L, (B) => {
          (!h || n(u).date !== n(Yt)[h - 1].date) && B(K);
        });
      }
      var ee = b(L, 2);
      {
        var I = (B) => {
          var z = kc();
          y(B, z);
        };
        O(ee, (B) => {
          h === n(co) && B(I);
        });
      }
      var q = b(ee, 2), R = G(q);
      {
        var U = (B) => {
          var z = xc(), ie = J(z, !0);
          P(
            (ne, We) => {
              le(z, "title", ne), F(ie, We);
            },
            [
              () => n(u).time.toLocaleString(),
              () => n(me).format(n(u).time)
            ]
          ), y(B, z);
        };
        O(R, (B) => {
          n(W).timestamps !== "Off" && B(U);
        });
      }
      var ve = b(R, 2);
      {
        var Ce = (B) => {
          var z = Xa(), ie = J(z, !0);
          P(
            (ne) => {
              Ke(z, 1, ne), F(ie, n(x) || "·");
            },
            [() => "nick " + Q(n(x))]
          ), y(B, z);
        }, Me = (B) => {
          var z = Sc(), ie = J(z, !0);
          P(
            (ne) => {
              Ke(z, 1, ne), le(z, "title", n(x)), F(ie, n(x));
            },
            [() => "nick " + Q(n(x))]
          ), H("click", z, (ne) => Or(n(x), ne.currentTarget)), H("contextmenu", z, (ne) => {
            ne.preventDefault(), Or(n(x), ne.currentTarget);
          }), y(B, z);
        }, nt = (B) => {
          var z = Tc(), ie = J(z, !0);
          P(() => F(ie, n(u).first.Mode ? "--" : "·")), y(B, z);
        };
        O(ve, (B) => {
          n(u).first.Source ? B(Ce) : n(x) ? B(Me, 1) : B(nt, -1);
        });
      }
      var j = b(ve, 2);
      {
        var de = (B) => {
          var z = Nc(), ie = J(z, !0);
          P(() => F(ie, n(u).first.Source.label)), H("click", z, () => xo(n(u).first)), y(B, z);
        };
        O(j, (B) => {
          n(u).first.Source && B(de);
        });
      }
      var ae = b(j, 2);
      {
        var Te = (B) => {
          var z = Cc();
          Ze(z, 21, () => n(u).rows, Ot, (ie, ne) => {
            var We = Ec();
            Ze(We, 21, () => tc(n(ne)), Ot, (tr, Ae) => {
              var ut = Za();
              let ct;
              var De = J(ut, !0);
              P(() => {
                Ke(ut, 1, Xe({
                  painted: n(Ae).painted,
                  bold: n(Ae).run.Bold,
                  italic: n(Ae).run.Italic,
                  underline: n(Ae).run.Underline,
                  strike: n(Ae).run.Strike
                })), ct = qr(ut, "", ct, {
                  width: "calc(var(--cell) * " + n(Ae).width + ")",
                  "--ink-cell": n(Ae).run.ArtFG ?? n(Ae).run.FG ?? "var(--ink)",
                  background: n(Ae).background
                }), F(De, n(Ae).text);
              }), y(tr, ut);
            }), y(ie, We);
          }), y(B, z);
        }, re = (B) => {
          var z = Ac();
          Ze(z, 21, () => Ya(ji(n(u).first), n(u).first.Runs), Ot, (ie, ne) => {
            var We = Kt(), tr = ye(We);
            {
              var Ae = (ct) => {
                var De = Mc(), Je = ye(De), Ht = J(Je, !0), rr = b(Je);
                {
                  var ze = (qt) => {
                    var bt = Kt(), ri = ye(bt);
                    Ha(ri, () => n(ne).href, (tl) => {
                      Xu(tl, {
                        get href() {
                          return n(ne).href;
                        }
                      });
                    }), y(qt, bt);
                  }, mt = /* @__PURE__ */ se(() => n(W).previews && Zu(n(ne).href));
                  O(rr, (qt) => {
                    n(mt) && qt(ze);
                  });
                }
                P(() => {
                  le(Je, "href", n(ne).href), F(Ht, n(ne).Text);
                }), y(ct, De);
              }, ut = (ct) => {
                var De = Za();
                let Je;
                var Ht = J(De, !0);
                P(() => {
                  Ke(De, 1, Xe({
                    bold: n(ne).Bold,
                    italic: n(ne).Italic,
                    underline: n(ne).Underline,
                    strike: n(ne).Strike
                  })), Je = qr(De, "", Je, { color: n(ne).FG, "background-color": n(ne).BG }), F(Ht, n(ne).Text);
                }), y(ct, De);
              };
              O(tr, (ct) => {
                n(ne).href ? ct(Ae) : ct(ut, -1);
              });
            }
            y(ie, We);
          }), y(B, z);
        };
        O(ae, (B) => {
          n(u).art ? B(Te) : B(re, -1);
        });
      }
      P(() => Ke(q, 1, Xe({
        msg: !0,
        mention: n(u).highlight,
        event: !n(x),
        mode: n(u).first.Mode
      }))), y(l, M);
    },
    (l) => {
      var u = Dc(), h = G(u);
      {
        var x = (R) => {
          var U = Dt();
          P(() => F(U, n(d))), y(R, U);
        }, M = (R) => {
          var U = Dt("No matching messages");
          y(R, U);
        }, L = (R) => {
          var U = Dt("No recent highlights.");
          y(R, U);
        }, K = (R) => {
          var U = Dt("No recent messages in this conversation.");
          y(R, U);
        }, ee = (R) => {
          var U = Dt("Select a channel to read its messages.");
          y(R, U);
        }, I = /* @__PURE__ */ se(() => n(r).some((R) => R.Buffers?.length)), q = (R) => {
          var U = Dt("Join a channel from the network list or your Irkki terminal.");
          y(R, U);
        };
        O(h, (R) => {
          n(E) ? n(D) ? R(M, 1) : n(ge) ? R(L, 2) : n(C) ? R(K, 3) : n(I) ? R(ee, 4) : R(q, -1) : R(x);
        });
      }
      y(l, u);
    }
  ), kt(er, (l) => p = l, () => p);
  var wa = b(er, 2);
  {
    var jo = (l) => {
      var u = Lc();
      H("click", u, () => {
        g($, !0), p.scrollTop = p.scrollHeight;
      }), y(l, u);
    };
    O(wa, (l) => {
      n(C) && !n(k) && !n($) && l(jo);
    });
  }
  var ya = b(wa, 2);
  {
    var Go = (l) => {
      var u = Rc(), h = J(u, !0);
      P(() => F(h, n(C).Typing)), y(l, u);
    };
    O(ya, (l) => {
      n(W).typing && n(C)?.Typing && l(Go);
    });
  }
  var Wo = b(ya, 2);
  {
    var Jo = (l) => {
      var u = Bc(), h = ye(u);
      {
        var x = (U) => {
          var ve = Oc(), Ce = J(ve, !0);
          P(() => F(Ce, n(qe).error)), y(U, ve);
        };
        O(h, (U) => {
          n(qe).error && U(x);
        });
      }
      var M = b(h, 2), L = G(M);
      Ha(L, () => n(a), (U) => {
        {
          let ve = /* @__PURE__ */ se(() => n(lt) || n(Ye)), Ce = /* @__PURE__ */ se(() => n(C).Label || n(C).Name);
          Wu(U, {
            get members() {
              return n(He);
            },
            get sending() {
              return n(ve);
            },
            get nick() {
              return n(C).OwnNick;
            },
            get name() {
              return n(Ce);
            },
            get draft() {
              return n(Dr)[n(a)];
            },
            set draft(Me) {
              n(Dr)[n(a)] = Me;
            }
          });
        }
      });
      var K = b(L, 2), ee = G(K);
      {
        var I = (U) => {
          var ve = Dt("Sending…");
          y(U, ve);
        }, q = (U) => {
          var ve = Dt("Confirm");
          y(U, ve);
        }, R = (U) => {
          var ve = Pc();
          y(U, ve);
        };
        O(ee, (U) => {
          n(lt) ? U(I) : n(qe).confirm ? U(q, 1) : U(R, -1);
        });
      }
      P(
        (U) => {
          K.disabled = U, le(K, "aria-label", n(qe).confirm ? "Confirm send" : "Send");
        },
        [
          () => n(lt) || n(Ye) || !n(qe).text.trim()
        ]
      ), Le("submit", M, mo), y(l, u);
    }, Vo = (l) => {
      var u = qc(), h = G(u), x = J(h, !0), M = b(h, 2);
      {
        var L = (K) => {
          var ee = Hc(), I = J(ee);
          P(() => F(I, `${n(Un).length ?? ""} messages`)), y(K, ee);
        };
        O(M, (K) => {
          n(C) && K(L);
        });
      }
      P(() => F(x, n(d) !== "Live" ? n(d) : n(te) && !n(te).Connected ? "Network offline" : "Read only")), y(l, u);
    };
    O(Wo, (l) => {
      n(Lr) && n(qe) && n(C) ? l(Jo) : l(Vo, -1);
    });
  }
  var ka = b(fa, 2);
  {
    var Yo = (l) => {
      var u = Fc();
      let h;
      var x = G(u);
      Wa(x, {
        get width() {
          return n(W).members;
        },
        set width(q) {
          n(W).members = q;
        }
      });
      var M = b(x, 2), L = b(G(M)), K = J(L, !0), ee = b(L), I = b(M, 2);
      Ze(
        I,
        21,
        () => n(He),
        Ot,
        (q, R) => {
          var U = zc(), ve = G(U), Ce = J(ve, !0), Me = b(ve), nt = J(Me, !0);
          P(
            (j, de, ae) => {
              Ke(U, 1, j), le(U, "title", n(R).Nick + (n(R).Away ? " · Away" : "")), le(U, "aria-label", n(R).Nick + (n(R).Away ? " (away)" : "")), Ke(ve, 1, de), F(Ce, n(R).Prefix), Ke(Me, 1, ae), F(nt, n(R).Nick);
            },
            [
              () => Xe({
                ignored: n(Pt).has(an(n(R).Nick)),
                absent: n(R).Away
              }),
              () => Xe(Q(n(R).Nick)),
              () => Xe(Q(n(R).Nick))
            ]
          ), H("click", U, (j) => Or(n(R).Nick, j.currentTarget)), H("contextmenu", U, (j) => {
            j.preventDefault(), Or(n(R).Nick, j.currentTarget);
          }), y(q, U);
        },
        (q) => {
          var R = Kc();
          y(q, R);
        }
      ), P(() => {
        h = qr(u, "", h, { "--members": n(W).members + "px" }), F(K, n(He).length);
      }), H("click", ee, () => g(w, !1)), y(l, u);
    };
    O(ka, (l) => {
      n(w) && !n(ge) && !n(C)?.Private && l(Yo);
    });
  }
  var vn = b(ka, 2), Xo = G(vn);
  {
    var Zo = (l) => {
      var u = Wc(), h = G(u), x = J(h, !0), M = b(h, 2), L = J(M, !0), K = b(M, 2);
      {
        var ee = (j) => {
          var de = Uc(), ae = b(G(de));
          Ni(ae, () => n(Ie).Name, (Te) => n(Ie).Name = Te), y(j, de);
        }, I = (j) => {
          var de = jc();
          y(j, de);
        }, q = (j) => {
          var de = Gc();
          y(j, de);
        };
        O(K, (j) => {
          n(Ie).Kind === "join" ? j(ee) : n(Ie).Kind === "part" ? j(I, 1) : n(Ie).Kind === "query" && j(q, 2);
        });
      }
      var R = b(K, 2);
      {
        var U = (j) => {
          var de = Qa(), ae = J(de, !0);
          P(() => F(ae, n(ft))), y(j, de);
        };
        O(R, (j) => {
          n(ft) && j(U);
        });
      }
      var ve = b(R, 2), Ce = G(ve), Me = b(Ce, 2), nt = J(Me, !0);
      P(() => {
        F(x, n(Ie).Kind === "join" ? "Join channel" : n(Ie).Kind === "part" ? "Leave channel?" : (n(Ie).Kind === "query" ? "Message" : ho[n(Ie).Kind]) + " " + n(Ie).Name + "?"), F(L, n(Yi)), Ce.disabled = n(Ye), Me.disabled = n(Ye) || n(lt) || n(d) !== "Live", F(nt, n(Ie).Kind === "join" ? "Join" : n(Ie).Kind === "part" ? "Leave" : n(Ie).Kind === "query" ? "Open chat" : "Confirm");
      }), Le("submit", u, (j) => {
        j.preventDefault(), n(Ie) && $t(n(Ie));
      }), H("click", Ce, () => Zt.close()), y(l, u);
    };
    O(Xo, (l) => {
      n(Ie) && l(Zo);
    });
  }
  kt(vn, (l) => Zt = l, () => Zt);
  var xa = b(vn, 2);
  kt(
    Mu(xa, {
      get notify() {
        return n(o);
      },
      toggle: _,
      get supported() {
        return s;
      },
      get prefs() {
        return n(W);
      },
      set prefs(l) {
        g(W, l, !0);
      }
    }),
    (l) => pe = l,
    () => pe
  );
  var Sa = b(xa, 2);
  kt(
    Bu(Sa, {
      get items() {
        return n(fo);
      },
      get current() {
        return n(a);
      },
      select: Fn
    }),
    (l) => cr = l,
    () => cr
  );
  var dn = b(Sa, 2), Ta = G(dn), Na = G(Ta), Ea = b(Na), Qo = b(Ta, 2);
  {
    var $o = (l) => {
      var u = $c(), h = ye(u), x = J(h), M = b(h, 2);
      {
        var L = (ee) => {
          var I = Jc();
          y(ee, I);
        }, K = (ee) => {
          var I = Qc(), q = ye(I);
          {
            var R = (re) => {
              var B = Vc(), z = J(B, !0);
              P((ie) => F(z, ie), [() => n(Rr).join(`
`)]), y(re, B);
            };
            O(q, (re) => {
              n(Rr).length && re(R);
            });
          }
          var U = b(q, 2);
          {
            var ve = (re) => {
              var B = Qa(), z = J(B, !0);
              P(() => F(z, n(ft))), y(re, B);
            };
            O(U, (re) => {
              n(ft) && re(ve);
            });
          }
          var Ce = b(U, 2), Me = G(Ce);
          {
            var nt = (re) => {
              var B = Xc(), z = ye(B), ie = b(z, 2), ne = b(ie, 2);
              {
                var We = (Ae) => {
                  var ut = Yc();
                  H("click", ut, () => Vn("query")), y(Ae, ut);
                }, tr = /* @__PURE__ */ se(() => !n(C)?.Private && n(Oe) !== n(C)?.OwnNick && (Jn(n(Oe)) || n(te)?.CanQuery && n(vr)));
                O(ne, (Ae) => {
                  n(tr) && Ae(We);
                });
              }
              P(() => z.disabled = !!n(qe)?.confirm || n(qe)?.uncertain), H("click", z, po), H("click", ie, () => Vn("whois")), y(re, B);
            };
            O(Me, (re) => {
              n(Lr) && !n(lt) && re(nt);
            });
          }
          var j = b(Me, 2);
          {
            var de = (re) => {
              var B = $a(), z = J(B);
              P((ie) => F(z, `${ie ?? ""} in this tab`), [
                () => n(Pt).has(an(n(Oe))) ? "Unignore" : "Ignore"
              ]), H("click", B, go), y(re, B);
            };
            O(j, (re) => {
              n(Oe) !== n(C)?.OwnNick && !n(C)?.Private && re(de);
            });
          }
          var ae = b(Ce, 2);
          {
            var Te = (re) => {
              var B = Zc();
              Ze(
                B,
                21,
                () => [
                  n(vr).Prefix?.includes("@") ? "deop" : "op",
                  n(vr).Prefix?.includes("+") ? "devoice" : "voice",
                  "kick"
                ],
                Ot,
                (z, ie) => {
                  var ne = $a(), We = J(ne, !0);
                  P(() => F(We, n(ie))), H("click", ne, () => Vn(n(ie))), y(z, ne);
                }
              ), y(re, B);
            };
            O(ae, (re) => {
              n(_o) && n(Lr) && !n(lt) && n(vr) && re(Te);
            });
          }
          y(ee, I);
        };
        O(M, (ee) => {
          n(Ye) ? ee(L) : ee(K, -1);
        });
      }
      P(() => F(x, `${n(te)?.Name ?? ""} / ${n(C)?.Name ?? ""}${n(vr)?.Away ? " · Away" : ""}`)), y(l, u);
    }, el = (l) => {
      var u = ev();
      y(l, u);
    };
    O(Qo, (l) => {
      n(Wn) ? l($o) : l(el, -1);
    });
  }
  kt(dn, (l) => Re = l, () => Re), P(() => {
    Ke(cn, 1, Xe({ open: n(m) })), ea = qr(cn, "", ea, { "--buffers": n(W).buffers + "px" }), Ke(ia, 1, Xe({ away: n(d) !== "Live" })), F(No, n(d)), le(ei, "title", "Browser session " + t.session), F(Do, t.session), Ke(la, 1, Xe({ push: !s })), F(Ro, `${n(C)?.Private ? "@" : ""}${(n(ge) ? "Highlights" : n(C)?.Name ?? "Channels") ?? ""}`), le(ti, "aria-pressed", n(k)), le(er, "data-density", n(W).density), le(er, "data-time", n(W).timestamps), ma = qr(er, "", ma, { "--font": n(W).font + "px" }), F(Na, n(Oe)), Ea.disabled = n(Ye);
  }), H("click", na, () => cr.open()), H("click", sa, () => pe.open()), Le("submit", la, un), H("click", ca, () => {
    g(m, !0), g(w, !1);
  }), H("click", ti, $n), Le("scroll", er, () => {
    n(k) || g($, p.scrollHeight - p.clientHeight - p.scrollTop <= 2);
  }), Le("cancel", vn, (l) => {
    n(Ye) && l.preventDefault();
  }), Le("close", dn, () => on = void 0), Le("cancel", dn, (l) => {
    n(Ye) && l.preventDefault();
  }), H("click", Ea, () => Re.close()), y(e, Qi), Cr();
}
Ar(["click", "contextmenu"]);
const Ei = document.getElementById("chat");
Ei.replaceChildren();
Yf(rv, { target: Ei, props: { session: Ei.dataset.session } });
