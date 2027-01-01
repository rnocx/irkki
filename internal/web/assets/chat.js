var Ar = Array.isArray, bl = Array.prototype.indexOf, Yr = Array.prototype.includes, ii = Array.from, bs = Object.defineProperty, Ut = Object.getOwnPropertyDescriptor, wl = Object.getOwnPropertyDescriptors, Fa = Object.prototype, yl = Array.prototype, ws = Object.getPrototypeOf, Ai = Object.isExtensible, kl = Object.prototype.hasOwnProperty;
const ys = () => {
};
function xl(e) {
  for (var t = 0; t < e.length; t++)
    e[t]();
}
function Sl() {
  var e, t, n = new Promise((i, a) => {
    e = i, t = a;
  });
  return { promise: n, resolve: e, reject: t };
}
function Tl(e, t) {
  if (Array.isArray(e))
    return e;
  if (!(Symbol.iterator in Object(e))) {
    const i = Math.min(
      t,
      /** @type {ArrayLike<T>} */
      e.length
    );
    return Array.from({ length: i }, (a, s) => (
      /** @type {ArrayLike<T>} */
      e[s]
    ));
  }
  const n = [];
  for (
    const i of
    /** @type {Iterable<T>} */
    e
  )
    if (n.push(i), n.length === t) break;
  return n;
}
const _e = 2, Nr = 4, Nl = 1 << 24, Rt = 16, Tt = 32, xt = 64, ks = 128, Jn = 256, St = 512, Ae = 2048, ut = 4096, at = 8192, qe = 16384, hr = 32768, hn = 1 << 25, Kr = 65536, Ii = 1 << 17, xn = 1 << 19, He = 1 << 28, El = 1 << 20, _n = 1 << 21, Fr = 1 << 22, At = 1 << 23, Cl = 1 << 27, It = 1 << 26, Sr = /* @__PURE__ */ Symbol("$state"), xs = /* @__PURE__ */ Symbol("component"), Ml = /* @__PURE__ */ Symbol("legacy props"), Ss = /* @__PURE__ */ Symbol("attributes"), Di = /* @__PURE__ */ Symbol("class"), Li = /* @__PURE__ */ Symbol("style"), Bi = /* @__PURE__ */ Symbol("text"), jn = /* @__PURE__ */ Symbol("form reset");
const Al = 1, Il = 2, Ts = 4, Dl = 8, Ll = 16, Bl = 1, Pl = 4, Rl = 8, Ol = 16, Hl = 1, Ns = {}, nt = /* @__PURE__ */ Symbol("uninitialized"), ql = "http://www.w3.org/1999/xhtml";
function jl(e) {
  console.warn("https://svelte.dev/e/derived_inert");
}
function zl(e) {
  console.warn("https://svelte.dev/e/select_multiple_invalid_value");
}
function Ul(e) {
  console.warn("https://svelte.dev/e/svelte_boundary_reset_noop");
}
function Es(e) {
  return e === this.v;
}
function Kl(e, t) {
  return e != e ? t == t : e !== t || e !== null && typeof e == "object" || typeof e == "function";
}
function Cs(e) {
  return !Kl(e, this.v);
}
function Fl(e) {
  throw new Error("https://svelte.dev/e/lifecycle_outside_component");
}
function Gl(e) {
  throw new Error("https://svelte.dev/e/each_key_duplicate");
}
function Wl(e) {
  throw new Error("https://svelte.dev/e/effect_in_teardown");
}
function Jl(e) {
  throw new Error("https://svelte.dev/e/effect_in_unowned_derived");
}
function Vl(e) {
  throw new Error("https://svelte.dev/e/effect_orphan");
}
function Yl(e) {
  throw new Error("https://svelte.dev/e/effect_update_depth_exceeded");
}
function Ms(e) {
  throw new Error("https://svelte.dev/e/invalid_bundler_config");
}
function Xl(e) {
  throw new Error("https://svelte.dev/e/props_invalid_value");
}
function Zl(e) {
  throw new Error("https://svelte.dev/e/state_descriptors_fixed");
}
function Ql(e) {
  throw new Error("https://svelte.dev/e/state_prototype_fixed");
}
function $l(e) {
  throw new Error("https://svelte.dev/e/state_unsafe_mutation");
}
function ef(e) {
  throw new Error("https://svelte.dev/e/svelte_boundary_reset_onerror");
}
let Gr = !1;
let Gi = !1, xr = [];
function As() {
  var e = xr;
  xr = [], xl(e);
}
function Wi(e) {
  if (xr.length === 0 && !fn) {
    var t = xr;
    queueMicrotask(() => {
      t === xr && As();
    });
  }
  xr.push(e);
}
function tf() {
  for (; xr.length > 0; )
    As();
}
const rf = -6145;
function ct(e, t) {
  e.f = e.f & rf | t;
}
function Sn(e) {
  (e.f & St) !== 0 || e.edges === null ? ct(e, 0) : ct(e, ut);
}
let vt = null;
function Vn(e) {
  vt = e;
}
function Ir(e, t = !1, n) {
  vt = {
    p: vt,
    i: !1,
    c: null,
    e: null,
    s: e,
    x: null,
    r: (
      /** @type {Effect} */
      pe
    ),
    l: null
  };
}
function Dr(e) {
  var t = (
    /** @type {ComponentContext} */
    vt
  ), n = t.e;
  if (n !== null) {
    t.e = null;
    for (var i of n)
      Ys(i);
  }
  return e !== void 0 && (t.x = e), t.i = !0, vt = t.p, Ji(e);
}
function Ji(e = {}) {
  return bs(e, xs, { value: !0 }), e;
}
function Is() {
  return !0;
}
let Ds = null;
function nf(e, t, n, i) {
  var a = t.map(pn);
  {
    i(a);
    return;
  }
}
function af(e) {
  for (; e.merged !== null; ) e = e.merged;
  return e;
}
// @__NO_SIDE_EFFECTS__
function pn(e) {
  var t = _e | Ae;
  return pe !== null && (pe.f |= xn), {
    ctx: vt,
    deps: null,
    dv: null,
    edges: null,
    effects: null,
    equals: Es,
    f: t,
    fn: e,
    reactions: null,
    mv: 0,
    rv: 0,
    v: (
      /** @type {V} */
      nt
    ),
    wv: 0,
    parent: pe,
    ac: null
  };
}
// @__NO_SIDE_EFFECTS__
function fe(e) {
  const t = /* @__PURE__ */ pn(e);
  return ao(t), t;
}
// @__NO_SIDE_EFFECTS__
function Vi(e) {
  const t = /* @__PURE__ */ pn(e);
  return t.equals = Cs, t;
}
function sf(e) {
  var t = e.effects;
  if (t !== null) {
    e.effects = null;
    for (var n = 0; n < t.length; n += 1)
      Ot(
        /** @type {Effect} */
        t[n]
      );
  }
}
function Yi(e) {
  var t = pe, n = e.parent;
  if (!Vt && n !== null && e.v !== nt && // if it was never evaluated before, it's guaranteed to fail downstream, so we try to execute instead
  (n.f & (qe | at)) !== 0)
    return jl(), Sn(e), e.v;
  pr(n);
  try {
    return sf(e), ho(e);
  } finally {
    pr(t);
  }
}
function Yn(e) {
  var t = (
    /** @type {Derived} */
    e
  );
  if (ia(t)) {
    var n = ze?.records, i = n?.get(t), a = i === void 0 ? null : co(t);
    if (i !== void 0 && qi(i.deps, i.dv, a)) {
      if (Mr(a)) return;
      n.delete(t), po(t, i);
    } else
      Yi(t);
  }
}
function of(e) {
  if (e.effects !== null)
    for (const t of e.effects)
      (t.teardown || (t.f & Cl) !== 0) && (t.teardown?.(), t.fn !== null && (t.teardown = ys), aa(t), $i(t));
}
function Ls(e) {
  if (e.effects !== null)
    for (const t of e.effects)
      t.teardown && t.fn !== null && bn(t);
}
let Er = null, Hr = null, Ee = null, Rn = null, De = null;
function Pi(e) {
  De = e;
}
function Xn(e) {
  var t = De = {
    reverted_values: new Map(De?.reverted_values),
    derived_cache: null,
    parent: De
  };
  for (const [n, i] of e ?? []) t.reverted_values.set(n, i);
  return t;
}
function Xi(e, t) {
  for (var n = De; n !== null; n = n.parent) {
    var i = n.reverted_values;
    if (t !== void 0) {
      var a = i.get(e);
      if (a === void 0 || a.v === an(e)) continue;
      i.set(t, {
        v: t.v,
        wv: na(),
        e: !1,
        assigned: !1
      });
    }
    i.delete(e), n.derived_cache?.clear();
  }
}
let Gt = null;
function an(e) {
  return e.v;
}
let ze = null, Ri = null;
var lf = /* @__PURE__ */ new Set();
let fn = !1, un = null, zn = null;
var Ga = 0, Un = 0;
function Zi() {
  return ++Un;
}
let ff = 1, xi = null, uf = 0;
const Oi = [], Zn = [];
function cf(e) {
  for (let t = Zn.length - 1; t >= 0; t--)
    e.wv >= Zn[t] && Oi[t].push(e);
}
class Wt {
  id = ff++;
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
    Hr === null ? Er = Hr = this : (Hr.next = this, this.prev = Hr), Hr = this;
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
    if ((t.f & He) !== 0) return !0;
    for (var n = this.folded.length - 1; n >= 0; n--) {
      var i = this.folded[n];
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
    for (var n = (
      /** @type {Effect | null} */
      t
    ); n !== null; n = n.parent)
      if (this.#c(n)) return !0;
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
  is_blocked_by(t, n = null) {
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
    (this.#s?.delete(t) || !this.#o?.has(t) && ((t.f & He) !== 0 || Gr)) && this.revalidate_branch(t), (this.#o ??= /* @__PURE__ */ new Set()).add(t);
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
    for (var n = t.first; n !== null; n = n.next) {
      var i = n.f;
      (i & (qe | at)) === 0 && !this.#c(n) && ((i & (Tt | xt | Ii)) === 0 && n.fn !== null && this.schedule(n, ut), this.revalidate_branch(n));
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
    var n = [];
    for (const o of this.#t)
      if (!((o.f & (qe | at)) !== 0 || (o.f & (Ae | ut)) === 0)) {
        for (var i = o, a = !1; i.parent !== null; ) {
          i = i.parent;
          var s = i.f;
          if ((s & (xt | Tt)) !== 0) {
            if (i.wv === t) {
              a = !0;
              break;
            }
            i.wv = t;
          }
        }
        a || n.push(i);
      }
    return this.#t = [], n;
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
    if (Ee = Rn = this, this.#e !== null && this.#n.length > 0) {
      for (const T of this.#n) {
        var t = this.#e.get(T) ?? 0;
        t <= 1 ? this.#e.delete(T) : this.#e.set(T, t - 1);
      }
      this.#n.length = 0;
    }
    if (De?.derived_cache?.clear(), this.started = !0, xi = this.id, this.#a !== null) {
      for (const [T, C] of this.#a) this.#m(T, C);
      this.#a.clear();
    }
    this.activate();
    for (var n = un = [], i = [], a = zn = []; this.#t.length > 0; ) {
      Ga++ > 1e3 && (this.#d(), _f());
      var s = ++uf, o = this.#h(s);
      Oi.push(o), Zn.push(s);
      try {
        for (let T = 0; T < o.length; T++) {
          var f = o[T];
          (f.f & qe) === 0 && this.#p(f, n, i, s);
        }
      } catch (T) {
        const C = this.#b();
        if (C)
          this.#f(i), this.#f(n), this.#f(this.#t), this.#f(a);
        else {
          for (const N of this.#t)
            ct(N, 0);
          for (const N of a)
            ct(N, 0);
        }
        this.#t = [];
        for (const N of o)
          Bs(N);
        throw C || this.discard(), T;
      } finally {
        Oi.pop(), Zn.pop();
      }
      if (this.#t.length > 0) {
        for (const T of i) this.#t.push(T);
        for (const T of n) this.#t.push(T);
        i.length = 0, n.length = 0;
      }
    }
    if (Ee = null, a.length > 0) {
      var v = Wt.ensure();
      for (const T of a)
        (T.f & (Ae | ut)) !== 0 && v.schedule(T, ut);
    }
    if (un = null, zn = null, this.merge_requests !== null && this.merge_requests.size > 0) {
      const T = Array.from(this.merge_requests, af).filter((C) => C !== this && C.linked && !C.is_fork).sort((C, N) => C.id - N.id);
      if (this.merge_requests.clear(), T.length > 0) {
        this.#f(i), this.#f(n);
        for (var _ = this, c = T.length; c--; ) {
          var d = T[c];
          d !== _ && (d.#k(_), _ = d);
        }
        return _;
      }
    }
    const w = this.#y();
    if (w)
      return this.#f(i), this.#f(n), w.#k(this), w;
    this.#S(!0), this.#x(this.#r);
    var y = On, k = jr;
    try {
      On = !0;
      var M = Wa(i);
      Wa(n, M);
    } finally {
      On = y, jr = k;
    }
    this.#i?.resolve();
    var g = (
      /** @type {Batch | null} */
      /** @type {unknown} */
      Ee
    );
    if (!this.#e?.size && (this.#t.length === 0 || g !== null) && this.#d(), g !== null && De !== null)
      for (const [T, C] of De.reverted_values)
        g.previous.get(T)?.wv !== C.wv && De.reverted_values.delete(T);
    return g;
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
  #p(t, n, i, a) {
    t.wv = a - 1;
    for (var s = t.first; s !== null; ) {
      var o = s.f, f = (o & (Tt | xt)) !== 0, v = f && s.wv < a, _ = v || (o & (at | Ii)) !== 0 || this.#c(s);
      if (!_ && s.fn !== null) {
        f ? (o & xt) !== 0 && (s.wv = a - 1) : (o & Nr) !== 0 ? n.push(s) : (o & El) !== 0 ? i.push(s) : ia(s) && bn(s);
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
    for (const n of this.current.keys())
      if (t.current.has(n)) return !0;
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
      (i.f & Rt) === 0 && (this.records?.get(i), (this.records ??= /* @__PURE__ */ new Map()).set(i, a), t.records?.delete(i));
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
    const n = () => t.discard();
    this.oncommit(n), this.ondiscard(n), t.merged = this, t.#d();
  }
  /**
   * Note that `effect` needs to be (re-)validated, without downgrading a DIRTY effect to MAYBE_DIRTY
   * @param {Effect} effect
   * @param {number} status DIRTY or MAYBE_DIRTY
   */
  #g(t, n) {
    (n === Ae || this.#a?.get(t) !== Ae) && (this.#a ??= /* @__PURE__ */ new Map()).set(t, n);
  }
  /**
   * @param {Effect[]} effects
   */
  #f(t) {
    for (var n = 0; n < t.length; n += 1) {
      var i = t[n], a = i.f & (Ae | ut);
      a !== 0 && (this.#g(i, i.dv === null ? ut : a), ct(i, 0));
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
  capture(t, n, i, a = !1, s = null) {
    var o = this.previous.get(t), f = gf(this, t);
    o === void 0 && (o = f?.previous.get(t), o === void 0 && (t.v !== nt || (t.f & (_e | Fr)) === 0) && (o = {
      v: t.v,
      wv: t.wv,
      e: (t.f & At) !== 0,
      assigned: (t.f & It) !== 0
    }), o !== void 0 && this.previous.set(t, o)), Vt ? Xi(t) : o !== void 0 && (De?.reverted_values.set(t, o), De?.derived_cache?.clear());
    var v = {
      v: n,
      wv: i ? t.wv : na(),
      e: a,
      // a write to a derived is an assignment
      assigned: (t.f & _e) !== 0,
      async: (t.f & Fr) !== 0
    };
    this.current.set(t, v), On && (jr ??= /* @__PURE__ */ new Set()).add(t), i && ra(), !this.is_fork && f !== null && f.previous.set(t, v), !this.is_fork && !i && f === null && mf(t, v), i || (Un++, this.mark(t, Ae, s));
  }
  deactivate() {
    Ee = Rn = ze = null;
  }
  flush() {
    var t = Xn(this.previous);
    try {
      this.#v(), Gr && lf.size > 0;
    } finally {
      Ga = 0, Ri = null, un = null, zn = null, De = t.parent, this.deactivate();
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
      cr?.size ? cr : null
    );
  }
  /** @param {(batch: Batch) => void} fn */
  ondiscard(t) {
    (this.#l ??= /* @__PURE__ */ new Map()).set(
      t,
      cr?.size ? cr : null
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
    t === null || t.size === 0 || (Xr(() => {
      for (const [i, a] of t) {
        if (a === null) {
          i(this);
          continue;
        }
        var n = Xn();
        for (const [s, o] of a)
          n.reverted_values.has(s) && n.reverted_values.set(s, o);
        try {
          i(this);
        } finally {
          De = n.parent;
        }
      }
    }), t.clear());
  }
  settled() {
    return (this.#i ??= Sl()).promise;
  }
  static ensure() {
    if (Ee === null) {
      const t = Ee = new Wt();
      Rn === null && !fn && Wi(() => {
        t.started || t.flush();
      });
    }
    return Ee;
  }
  /**
   * Make this the current batch, and its view of the world the active one
   */
  activate() {
    Ee = this, ze = this, xi !== this.id && (xi = null);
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
    return ze === this ? t() : wf(() => (this.activate(), t()));
  }
  /**
   * The record of `reaction` in this batch's view of the world, i.e. that of this batch
   * or of the (earlier) batches whose changes it includes, if any
   * @param {Reaction} reaction
   * @returns {BatchRecord | undefined}
   */
  get_record(t) {
    var n = this.records?.get(t);
    return n;
  }
  /**
   * @param {Value} signal
   * @param {number} status should be DIRTY or MAYBE_DIRTY
   * @param {Effect[] | null} [updated_during_traversal]
   * @returns {void}
   */
  mark(t, n, i = null) {
    var a = t.reactions;
    if (a !== null)
      for (var s = a.length, o = 0; o < s; o++) {
        var f = a[o], v = f.f, _ = (v & Ae) === 0;
        if ((v & _e) !== 0) {
          _ && ct(f, n);
          var c = (
            /** @type {Derived} */
            f
          );
          c.mv !== Un && (c.mv = Un, this.mark(c, ut, i));
        } else if (_) {
          var d = (
            /** @type {Effect} */
            f
          );
          (v & Rt) !== 0 && Qt !== null && (ct(d, n), Qt.add(d)), i !== null ? (ct(d, n), i.push(d)) : this.schedule(d, n);
        }
      }
  }
  /**
   * Schedule `effect` to be (re-)validated when this batch is processed.
   * @param {Effect} effect
   * @param {number} status DIRTY or MAYBE_DIRTY
   */
  schedule(t, n) {
    if (Ri = t, Rn === this || !this.started && !this.is_fork && t === ve) {
      this.#m(t, n);
      return;
    }
    if (!this.started && !this.is_fork && this.prev === null && this.next === null && ze === null) {
      this.#m(t, n);
      return;
    }
    (t.f & _n) === 0 && (n = ut), this.#g(t, n);
  }
  /**
   * @param {Effect} effect
   * @param {number} status
   */
  #m(t, n) {
    (t.f & Ae) === 0 && ct(t, n), this.#t.push(t);
  }
  /** @param {boolean} commit whether the effects' runs become global state */
  #S(t = !1) {
    var n = this.records;
    if (n !== null) {
      this.records = null;
      for (const [a, s] of n)
        if ((a.f & (_e | qe)) === 0) {
          var i = !1;
          t && !i && po(a, s), tu(a);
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
      var t = this.prev, n = this.next;
      t === null ? Er = n : t.next = n, n === null ? Hr = t : n.prev = t, this.linked = !1, this.#S();
    }
  }
}
let vf = null;
function df(e) {
  return hf(e);
}
function hf(e) {
  var t = fn, n = ze !== Ee ? ze : null;
  fn = !0;
  try {
    for (var i; ; ) {
      if (tf(), Ee === null)
        return (
          /** @type {T} */
          i
        );
      Ee.flush();
    }
  } finally {
    fn = t, ze = n;
  }
}
function _f() {
  try {
    Yl();
  } catch (e) {
    oi(e, Ri);
  }
}
var On = !1, jr = null;
let Qt = null, cr = null;
function pf(e) {
  if ((e.f & (Nr | hr)) !== Nr) return !1;
  for (var t = e.b; t !== null; t = t.parent)
    if (t.is_pending)
      return t.defer_effect(e), !0;
  return !1;
}
function Wa(e, t = null) {
  var n = e.length;
  if (n === 0) return t;
  for (var i = 0; i < n; ) {
    var a = e[i++];
    if ((a.f & (qe | at)) === 0 && // don't run if already marked for destruction in the next batch
    // (this can happen if an effect writes a value which e.g. makes an if block falsy)
    !Ee?.is_skipped(a) && !pf(a) && ia(a)) {
      Qt = /* @__PURE__ */ new Set();
      var s = gn;
      if (bn(a), a.edges === null && a.first === null && a.nodes === null && a.teardown === null && a.ac === null && fi(a), Qt?.size > 0) {
        var o = De;
        t !== null && Xn(t);
        var f = cr;
        cr = new Map(t);
        try {
          for (const _ of Qt) {
            if ((_.f & (qe | at)) !== 0 || Ee?.is_skipped(_)) continue;
            const c = [_];
            let d = _.parent;
            for (; d !== null; )
              Qt.has(d) && (Qt.delete(d), c.push(d)), d = d.parent;
            for (let w = c.length - 1; w >= 0; w--) {
              const y = c[w];
              (y.f & (qe | at)) !== 0 || Ee?.is_skipped(y) || bn(y);
            }
          }
        } finally {
          cr = f, Qt?.clear(), De = o;
        }
      }
      if (gn !== s && Ee !== null && jr !== null)
        for (const _ of jr) {
          var v = Ee.current.get(_);
          v !== void 0 && v.wv > s && (t ??= /* @__PURE__ */ new Map()).set(_, v);
        }
    }
    jr?.clear();
  }
  return Qt = null, t;
}
function gf(e, t) {
  for (var n = e.next; n !== null && (n.is_fork || !n.current.has(t)); )
    n = n.next;
  return n;
}
function mf(e, t) {
  ra(), e.v = t.v, e.wv = t.wv, e.f = t.e ? e.f | At : e.f & ~At, (e.f & _e) !== 0 && (e.f |= It, Sn(
    /** @type {Derived} */
    e
  ));
}
let bf = !1;
function wf(e) {
  var t = ze;
  ze = null;
  try {
    return e();
  } finally {
    ze = t;
  }
}
function Bs(e, t) {
  ct(e, 0);
  for (var n = e.first; n !== null; )
    Bs(n), n = n.next;
}
function Qn(e, t) {
  var n = {
    f: 0,
    v: e,
    reactions: null,
    equals: Es,
    rv: 0,
    wv: 0
  };
  return n;
}
// @__NO_SIDE_EFFECTS__
function H(e, t) {
  const n = Qn(e);
  return ao(n), n;
}
// @__NO_SIDE_EFFECTS__
function yf(e, t = !1, n = !0) {
  const i = Qn(e);
  return t || (i.equals = Cs), i;
}
function Kn(e) {
  if (ve !== null) {
    var t = ve.f;
    ((t & Ii) !== 0 || !Kt && (t & (_e | Rt | Fr)) !== 0) && Is() && (Ft === null || !Ft.has(e)) && $l();
  }
}
function p(e, t, n = !1) {
  return Kn(e), ur(e, t, n);
}
function ur(e, t, n = !1) {
  let i = n ? Ct(t) : t;
  return Hi(e, i, zn);
}
function Hi(e, t, n = null) {
  var i = e.equals(t) && (e.f & At) === 0, a = Gt?.get(e);
  if (!i || a !== void 0) {
    var s = Wt.ensure();
    (e.f & (_e | Ae | It)) === (_e | Ae) && Yi(
      /** @type {Derived} */
      e
    ), s.capture(e, t, i, !1, n), pe !== null && (pe.f & (Ae | ut | Tt | xt)) === 0 && Vf(e);
  } else Vt && Xi(e);
  return t;
}
function Ja(e) {
  ur(e, e.v + 1);
}
function Va(e) {
  var t = Vt && e.wv <= ui ? De?.reverted_values.get(e) : void 0;
  return (t ?? Gt?.get(e) ?? e).v;
}
function Ct(e) {
  if (typeof e != "object" || e === null || Sr in e || xs in e)
    return e;
  const t = ws(e);
  if (t !== Fa && t !== yl)
    return e;
  var n = /* @__PURE__ */ new Map(), i = Ar(e), a = /* @__PURE__ */ H(0), s = Tr, o = (_) => {
    if (Tr === s)
      return _();
    var c = ve, d = Tr;
    Jt(null), Za(s);
    var w = _();
    return Jt(c), Za(d), w;
  }, f = (
    /** @type {any} */
    e
  );
  i && n.set("length", /* @__PURE__ */ H(
    /** @type {any[]} */
    e.length
  ));
  var v = (_, c) => o(() => {
    var d = c?.writable ? c.value : nt, w = /* @__PURE__ */ H(d);
    try {
      w.v = Ct(d);
    } catch {
    }
    return w;
  });
  return new Proxy(f, {
    defineProperty(_, c, d) {
      (!("value" in d) || d.configurable === !1 || d.enumerable === !1 || d.writable === !1) && Zl(), Kn(a);
      var w = n.get(c);
      return w === void 0 ? o(() => {
        var y = /* @__PURE__ */ H(d.value);
        return n.set(c, y), y;
      }) : ur(w, d.value, !0), !0;
    },
    deleteProperty(_, c) {
      Kn(a);
      var d = n.get(c);
      if (d === void 0) {
        var w = Ut(_, c);
        if (w === void 0) return !0;
        d = v(c, w), n.set(c, d);
      } else if (an(d) === nt)
        return Vt && Xi(d, a), !0;
      return ur(d, nt), Ja(a), !0;
    },
    get(_, c, d) {
      if (c === Sr)
        return e;
      var w = n.get(c);
      if (w === void 0) {
        var y = c in _, k = y ? Ut(_, c) : void 0;
        (!y || k?.writable || !k && ve !== null) && (w = o(() => {
          var g = k ? Ct(_[c]) : nt, T = /* @__PURE__ */ H(g);
          return T;
        }), n.set(c, w));
      }
      if (w !== void 0) {
        var M = r(w);
        return M !== nt ? M : Reflect.get(
          t,
          c,
          d
        );
      }
      return Reflect.get(_, c, d);
    },
    getOwnPropertyDescriptor(_, c) {
      this.has?.(_, c);
      var d = Reflect.getOwnPropertyDescriptor(_, c), w = n.get(c);
      if (w === void 0 && d === void 0 && ve !== null && (w = v(c, d), n.set(c, w)), w !== void 0) {
        var y = r(w);
        if (y === nt)
          return;
        if (d && "value" in d)
          d.value = y;
        else
          return {
            enumerable: !0,
            configurable: !0,
            value: y,
            writable: !0
          };
      }
      return d;
    },
    has(_, c) {
      if (c === Sr)
        return !0;
      var d = n.get(c), w = d === void 0 && Reflect.has(_, c);
      if (d !== void 0 || (pe !== null || ve !== null) && (!w || Ut(_, c)?.writable)) {
        d === void 0 && (d = o(() => {
          var k = w ? Ct(_[c]) : nt, M = /* @__PURE__ */ H(k);
          return M;
        }), n.set(c, d));
        var y = r(d);
        return y !== nt || c in t;
      }
      return w;
    },
    set(_, c, d, w) {
      Kn(a);
      var y = n.get(c), k = Ut(_, c), M = y === void 0 ? k !== void 0 : an(y) !== nt;
      if (!M && k === void 0 && c in _) {
        var g = Ut(t, c) ?? Ut(Fa, c);
        if (!g?.writable || !Ai(_)) return !0;
      }
      if (i && c === "length")
        for (var T = d; T < an(
          /** @type {Source<number>} */
          y
        ); T += 1) {
          var C = n.get(T + "");
          C === void 0 && T in _ && (C = v(T + "", Ut(_, T)), n.set(T + "", C)), C !== void 0 && ur(C, nt);
        }
      if (y === void 0)
        (!M || k?.writable) && (y = v(c, k), ur(y, Ct(d)), n.set(c, y));
      else {
        var N = o(() => Ct(d));
        ur(y, N);
      }
      if (k?.set && k.set.call(w, d), !M) {
        if (i && typeof c == "string") {
          var Y = (
            /** @type {Source<number>} */
            n.get("length")
          ), X = Number(c);
          Number.isInteger(X) && X >= an(Y) && ur(Y, X + 1);
        }
        Ja(a);
      }
      return !0;
    },
    ownKeys(_) {
      r(a);
      var c = Reflect.ownKeys(_).filter((y) => {
        var k = n.get(y);
        return k === void 0 || Va(k) !== nt;
      });
      for (var [d, w] of n)
        Va(w) !== nt && !kl.call(_, d) && c.push(d);
      return c;
    },
    setPrototypeOf() {
      Ql();
    }
  });
}
function $n(e) {
  try {
    if (e !== null && typeof e == "object" && Sr in e)
      return e[Sr];
  } catch {
  }
  return e;
}
function Ps(e, t) {
  return Object.is($n(e), $n(t));
}
var $t, Rs = Ms, Os = Ms;
function kf() {
  if ($t === void 0) {
    $t = window;
    var e = Element.prototype, t = Node.prototype, n = Text.prototype;
    Rs = Ut(t, "firstChild").get, Os = Ut(t, "nextSibling").get, Ai(e) && (e[Di] = void 0, e[Ss] = null, e[Li] = void 0, e.__e = void 0), Ai(n) && (n[Bi] = void 0);
  }
}
function xf(e) {
  return document.createTextNode(e);
}
function Wr() {
  return document.createTextNode("");
}
// @__NO_SIDE_EFFECTS__
function Cr(e) {
  return (
    /** @type {TemplateNode | null} */
    Rs.call(e)
  );
}
// @__NO_SIDE_EFFECTS__
function Tn(e) {
  return (
    /** @type {TemplateNode | null} */
    Os.call(e)
  );
}
function q(e, t) {
  return /* @__PURE__ */ Cr(e);
}
function xe(e, t = !1) {
  {
    var n = /* @__PURE__ */ Cr(e);
    return Ef(n) && Fs(n) === "" ? /* @__PURE__ */ Tn(n) : n;
  }
}
function O(e, t = !1) {
  return /* @__PURE__ */ Cr(e);
}
function m(e, t = 1, n = !1) {
  let i = e;
  for (; t--; )
    i = /** @type {TemplateNode} */
    /* @__PURE__ */ Tn(i);
  return i;
}
function Sf(e) {
  e.textContent = "";
}
function Hs() {
  if (cr === null) return !1;
  var e = (
    /** @type {Effect} */
    pe.f
  );
  return (e & hr) !== 0;
}
function Tf(e, t, n) {
  return (
    /** @type {T extends keyof HTMLElementTagNameMap ? HTMLElementTagNameMap[T] : Element} */
    n ? document.createElement(e, { is: n }) : document.createElement(e)
  );
}
function ei() {
  return document.createDocumentFragment();
}
function Nf(e = "") {
  return document.createComment(e);
}
function qs(e, t, n = "") {
  if (t.startsWith("xlink:")) {
    e.setAttributeNS("http://www.w3.org/1999/xlink", t, n);
    return;
  }
  return e.setAttribute(t, n);
}
function Ef(e) {
  return e instanceof Comment;
}
function js(e) {
  return e.nodeName;
}
function zs(e) {
  return (
    /** @type {TemplateNode | null} */
    e.lastChild
  );
}
function Us(e) {
  return (
    /** @type {TemplateNode | null} */
    e.parentNode
  );
}
function _r(e, t) {
  return e.appendChild(t);
}
function ai(e, t) {
  e.before(t);
}
function Ks(e) {
  e.remove();
}
function Cf(e, t) {
  return (
    /** @type {ChildNode} */
    e.removeChild(t)
  );
}
function Mf(e, t) {
  e.nodeValue = t;
}
function Fs(e) {
  return e.nodeValue;
}
function Af(e, t) {
  e.value = t ?? "";
}
function If(e, t) {
  e.checked = t;
}
function Df(e, t) {
  return e.getAttribute(t);
}
function si(e, t) {
  e.removeAttribute(t);
}
function Lf(e, t) {
  return e.hasAttribute(t);
}
function Bf(e, t) {
  e.innerHTML = t;
}
function Gs(e, t) {
  return document.importNode(e, t);
}
function Ws(e, t, n, i) {
  e.addEventListener(t, n, i);
}
function Pf(e, t, n, i) {
  e.removeEventListener(t, n, i);
}
function Rf(e, t, n, i) {
  e.style.setProperty(t, n, i);
}
function Of(e, t) {
  e.style.removeProperty(t);
}
function Hf(e, t) {
  e.style.cssText = t;
}
function qf(e) {
  var t = pe;
  if (t === null)
    return e;
  if ((t.f & hr) === 0 && (t.f & Nr) === 0)
    throw e;
  oi(e, t);
}
function oi(e, t) {
  if (e === Ns)
    throw e;
  if (!(t !== null && (t.f & qe) !== 0)) {
    for (; t !== null; ) {
      if ((t.f & ks) !== 0 && (t.f & (qe | hn)) === 0) {
        if ((t.f & hr) === 0)
          throw e;
        try {
          t.b.error(e);
          return;
        } catch (n) {
          e = n;
        }
      }
      t = t.parent;
    }
    throw e;
  }
}
function jf(e) {
  pe === null && (ve === null && Vl(), Jl()), Vt && Wl();
}
function zf(e, t) {
  var n = t.last;
  n === null ? t.last = t.first = e : (n.next = e, e.prev = n, t.last = e);
}
function gr(e, t) {
  var n = pe;
  n !== null && (n.f & at) !== 0 && (e |= at);
  var i = {
    ctx: vt,
    deps: null,
    dv: null,
    edges: null,
    nodes: null,
    f: e | Ae | St,
    first: null,
    fn: t,
    last: null,
    next: null,
    parent: n,
    b: n && n.b,
    prev: null,
    teardown: null,
    wv: 0,
    ac: null,
    r: Ds
  }, a = i;
  if ((e & Nr) !== 0)
    un !== null ? un.push(i) : Wt.ensure().schedule(i, Ae);
  else if (t !== null) {
    try {
      bn(i);
    } catch (o) {
      throw Ot(i), o;
    }
    a.edges === null && a.teardown === null && a.nodes === null && a.first === a.last && // either `null`, or a singular child
    (a.f & xn) === 0 && (a = a.first, (e & Rt) !== 0 && (e & Kr) !== 0 && a !== null && (a.f |= Kr));
  }
  if (a !== null && (a.parent = n, n !== null && zf(a, n), ve !== null && (ve.f & _e) !== 0 && (e & xt) === 0)) {
    var s = (
      /** @type {Derived} */
      ve
    );
    (s.effects ??= []).push(a);
  }
  return i;
}
function Uf() {
  return ve !== null && !Kt;
}
function Js(e) {
  const t = gr(0, null);
  return ct(t, 0), t.teardown = e, t;
}
function Vs(e) {
  jf();
  var t = (
    /** @type {Effect} */
    pe.f
  ), n = !ve && (t & Tt) !== 0 && vt !== null && !vt.i;
  if (n) {
    var i = (
      /** @type {ComponentContext} */
      vt
    );
    (i.e ??= []).push(e);
  } else
    return Ys(e);
}
function Ys(e) {
  return gr(Nr, e);
}
function Kf(e) {
  Wt.ensure();
  const t = gr(xt | xn, e);
  return (n = {}) => new Promise((i) => {
    n.outro ? Jr(t, () => {
      Ot(t), i(void 0);
    }) : (Ot(t), i(void 0));
  });
}
function Xs(e) {
  return gr(Nr, e);
}
function Qi(e, t = 0) {
  return gr(t, e);
}
function D(e, t = [], n = [], i = []) {
  nf(i, t, n, (a) => {
    gr(0, () => {
      e(...a.map(r));
    });
  });
}
function li(e, t = 0) {
  var n = gr(Rt | t, e);
  return n;
}
function vr(e) {
  return gr(Tt | xn, e);
}
function Zs(e) {
  var t = e.teardown;
  if (t !== null) {
    e.teardown = null;
    const n = Vt, i = ui, a = De, s = ve;
    Xa(!0), Jt(null);
    try {
      t.call(null);
    } catch (o) {
      oi(o, e.parent);
    } finally {
      Xa(n, i), Pi(a), Jt(s);
    }
  }
}
function $i(e, t = !1, n = null) {
  var i = n === null ? e.first : n.next;
  for (n === null && (e.first = e.last = null); i !== null; ) {
    var a = i.next;
    (i.f & xt) !== 0 ? (n !== null && fi(i), Qs(i)) : Ot(i, t), i = a;
  }
}
function Ff(e) {
  for (var t = e.first; t !== null; ) {
    var n = t.next;
    (t.f & xt) !== 0 ? (fi(t), Qs(t)) : (t.f & Tt) === 0 && Ot(t), t = n;
  }
}
function Qs(e) {
  e.parent = e.prev = e.next = null, cf(e);
}
function Ot(e, t = !0) {
  var n = !1;
  t && e.nodes !== null && e.nodes.end !== null && (Gf(
    e.nodes.start,
    /** @type {TemplateNode} */
    e.nodes.end
  ), n = !0), e.f |= hn, $i(e, t && !n), aa(e);
  var i = e.nodes && e.nodes.t;
  if (i !== null)
    for (const s of i)
      s.stop();
  Zs(e), e.f ^= hn, e.f |= qe;
  var a = e.parent;
  a !== null && a.first !== null && fi(e), e.next = e.prev = e.teardown = e.ctx = e.deps = e.dv = e.edges = e.fn = e.nodes = e.ac = e.b = e.r = null;
}
function Gf(e, t) {
  for (; e !== null; ) {
    var n = e === t ? null : /* @__PURE__ */ Tn(e);
    Ks(
      /** @type {ChildNode} */
      e
    ), e = n;
  }
}
function fi(e) {
  var t = e.parent, n = e.prev, i = e.next;
  n !== null && (n.next = i), i !== null && (i.prev = n), t !== null && (t.first === e && (t.first = i), t.last === e && (t.last = n));
}
function Jr(e, t, n = !0) {
  var i = [];
  e.f |= Jn, $s(e, i, !0);
  var a = () => {
    n && Ot(e), t && t();
  }, s = i.length;
  if (s > 0) {
    var o = De, f = () => {
      if (!--s) {
        var _ = De;
        try {
          o && (o.derived_cache?.clear(), Pi(o)), a();
        } finally {
          o && Pi(_);
        }
      }
    };
    for (var v of i)
      v.out(f);
  } else
    a();
}
function $s(e, t, n) {
  if ((e.f & at) === 0) {
    e.f ^= at;
    var i = e.nodes && e.nodes.t;
    if (i !== null)
      for (const f of i)
        (f.is_global || n) && t.push(f);
    for (var a = e.first; a !== null; ) {
      var s = a.next;
      if ((a.f & (xt | He)) === 0) {
        var o = (a.f & Kr) !== 0 || // If this is a branch effect without a block effect parent,
        // it means the parent block effect was pruned. In that case,
        // transparency information was transferred to the branch effect.
        (a.f & Tt) !== 0 && (e.f & Rt) !== 0;
        $s(a, t, o ? n : !1);
      }
      a = s;
    }
  }
}
function dr(e) {
  if ((e.f & (Jn | at)) !== 0) {
    var t = (e.f & He) === 0;
    t && (e.f &= ~Jn), eo(e, !0, t);
  }
}
function eo(e, t, n) {
  e.f &= ~at;
  var i = Gr;
  ((e.f & (Ae | ut)) !== 0 || i) && Wt.ensure().schedule(e, ut);
  for (var a = e.first; a !== null; ) {
    var s = a.next, o = (a.f & Kr) !== 0 || (a.f & Tt) !== 0;
    (a.f & (Jn | xt | He)) === 0 && eo(a, o ? t : !1, n), a = s;
  }
  var f = e.nodes && e.nodes.t;
  if (n && f !== null)
    for (const v of f)
      (v.is_global || t) && v.in();
}
function to(e, t) {
  if (e.nodes)
    for (var n = e.nodes.start, i = e.nodes.end; n !== null; ) {
      var a = n === i ? null : /* @__PURE__ */ Tn(n);
      _r(t, n), n = a;
    }
}
let Ya = !1;
function Wf() {
  Ya || (Ya = !0, Ws(
    document,
    "reset",
    (e) => {
      if (!(e.target instanceof HTMLFormElement)) return;
      const t = e.target;
      Promise.resolve().then(function n() {
        if (e.eventPhase !== Event.NONE) {
          setTimeout(n);
          return;
        }
        if (!e.defaultPrevented) {
          var i = (
            /** @type {HTMLFormControlsCollection} */
            Reflect.get(HTMLFormElement.prototype, "elements", t)
          );
          for (const a of i)
            a[jn]?.();
        }
      });
    },
    // In the capture phase to guarantee we get noticed of it (no possibility of stopPropagation)
    { capture: !0 }
  ));
}
function ro(e) {
  var t = ve, n = pe;
  Jt(null), pr(null);
  try {
    return e();
  } finally {
    Jt(t), pr(n);
  }
}
function ea(e, t, n, i = n) {
  e.addEventListener(t, () => ro(n));
  const a = (
    /** @type {any} */
    e[jn]
  );
  a ? e[jn] = () => {
    a(), i(!0);
  } : e[jn] = () => i(!0), Wf();
}
function no(e, t) {
  return t !== null && typeof t == "object" ? e.some((n) => n === t || $n(n) === t) : e.includes(t);
}
function Jf(e, t) {
  if (Ar(e) && t.some((o) => o !== null && typeof o == "object")) {
    var n = /* @__PURE__ */ new Map();
    for (var i of e) {
      var a = $n(i);
      a !== i && n.set(a, i);
    }
    for (var s = 0; s < t.length; s++)
      t[s] = n.get(t[s]) ?? t[s];
  }
  return Ct(t);
}
let Vt = !1, ui = 0;
function Xa(e, t = gn) {
  Vt = e, ui = t;
}
let io = { v: void 0, wv: 0, e: !1, assigned: !1 }, ve = null, Fn = null, Kt = !1;
function Jt(e) {
  ve = e;
}
let pe = null;
function pr(e) {
  pe = e;
}
let Ft = null;
function ao(e) {
  ve !== null && ((ve.f & _n) !== 0 || (ve.f & _e) !== 0) && (Ft ??= /* @__PURE__ */ new Set()).add(e);
}
let Ie = null, cn = null, zt = null;
function Vf(e) {
  Fn !== null && (zt ??= []).push(e);
}
let gn = 1;
const so = [];
let Mt = 1, zr = 1;
function ta() {
  return zr - Mt - (Ie === null ? 0 : Ie.length);
}
let Yf = 0, Tr = 0;
function Za(e) {
  Tr = e;
}
let mn = 0, oo = null, ti = 0;
function ra() {
  (mn !== 0 || Gt !== null) && (oo?.clear(), ti = Zi());
}
function Xf() {
  mn = 0, oo = null;
}
function na(e = !1) {
  return e || ra(), ++gn;
}
function lo(e) {
  return Yn(e), e.wv;
}
function qi(e, t, n = null) {
  if (e !== null)
    for (var i = 0; i < t.length; i++) {
      var a = lo(e[i]);
      if (Mr(n)) return !0;
      if (a !== t[i]) return !1;
    }
  return !0;
}
function fo(e, t, n = null, i = null) {
  if (e !== null)
    for (var a = 0; a < e.length; a++) {
      if (Mr(n)) return !1;
      var s = e[a];
      if ((s.f & _e) === 0) {
        if (lo(s) > t) return !0;
        continue;
      }
      var o = (
        /** @type {Derived} */
        s
      );
      if (Yn(
        /** @type {Derived} */
        s
      ), Mr(n)) return !1;
      if (o.wv > t) {
        var f = o === s ? (s.f & It) !== 0 : !("dv" in o);
        if (f) return !0;
        if (i === null)
          i = /* @__PURE__ */ new Set();
        else if (i.has(o))
          continue;
        if (fo(
          /** @type {DerivedRecord} */
          o.deps,
          t,
          n,
          i
        ))
          return !0;
        i.add(o);
      }
    }
  return !1;
}
function uo(e) {
  return (e.f & (Rt | Fr)) !== 0 && ze?.get_record(e) || e;
}
function co(e) {
  var t = (e.f & _e) !== 0 ? (
    /** @type {Derived} */
    e.parent
  ) : (
    /** @type {Effect} */
    e
  );
  return Mr(t) ? null : t;
}
function Mr(e) {
  return e !== null && (e.f & qe) !== 0;
}
function ia(e) {
  var t = e.f;
  if ((t & (Ae | ut)) === 0)
    return !1;
  if ((t & (Ae | It)) === Ae) return !0;
  var n = co(e);
  if ((t & It) !== 0) {
    if (fo(e.deps, e.wv, n)) return !0;
  } else {
    var i = uo(e), a = i.deps, s = i.dv;
    if (s === null) return !0;
    if (mn !== 0 && (t & (St | _e)) === _e && Gt === null) {
      var o = (
        /** @type {Derived} */
        e
      ), f = ti;
      if (o.mv === f) return !1;
      if (!qi(a, s, n)) return !0;
      f === ti && !Mr(n) && (o.mv = f);
    } else if (!qi(a, s, n))
      return !0;
  }
  return Mr(n) || (t & St) !== 0 && ct(e, 0), !1;
}
function vo(e, t, n, i = Ae) {
  var a = e.reactions;
  if (a !== null && !(Ft !== null && Ft.has(e)))
    for (var s = 0; s < a.length; s++) {
      var o = a[s];
      if ((o.f & _e) !== 0) {
        var f = (
          /** @type {Derived} */
          o
        );
        if (f.mv === n) continue;
        f.mv = n, vo(f, t, n, ut);
      } else t === o && Wt.ensure().schedule(t, i);
    }
}
let qr = null;
function Zf(e) {
  return (e & Fr) === 0 && (e & (Rt | hr)) !== (Rt | hr) ? !1 : ze !== null && ze === Ee;
}
function ho(e) {
  var t = Ie, n = Mt, i = cn, a = zt, s = ve, o = Fn, f = Ft, v = vt, _ = Kt, c = Tr, d = e.f, w = e.deps;
  Mt = zr, Ie = /** @type {null | Value[]} */
  null, cn = null, zt = null, ve = (d & (Tt | xt)) === 0 ? e : null, Ft = null, Fn = e, Vn(e.ctx), Kt = !1, Tr = ++Yf;
  var y = qr;
  qr = null;
  try {
    e.f |= _n;
    var k = (
      /** @type {Function} */
      e.fn
    ), M = k();
    if (e.f |= hr, $a(e, d, M, !1), zt !== null && Is() && !Kt && // bail out if the effect didn't read anything
    zr > Mt && (e.f & (_e | ut | Ae)) === 0)
      for (var g = Zi(), T = 0; T < /** @type {Source[]} */
      zt.length; T++)
        vo(
          zt[T],
          /** @type {Effect} */
          e,
          g
        );
    return zt !== null && s !== null && s === o && s !== e && (a === null ? a = zt : a.push(.../** @type {Source[]} */
    zt)), M;
  } catch (N) {
    var C = N;
    try {
      bf && d & _e, C = qf(N);
    } finally {
      $a(e, d, C, C === N);
    }
    return C;
  } finally {
    qr?.signal, Ie !== null && Qa(Ie, Ie.length), w !== null && Qa(w, ta()), e.f ^= _n, zr = Mt, Mt = n, Ie = t, cn = i, zt = a, ve = s, Fn = o, Ft = f, Vn(v), Kt = _, Tr = c, qr = y;
  }
}
function Qa(e, t) {
  if (Mt === 1)
    for (let n = 0; n < t; n++) e[n].rv = 0;
  else
    for (let n = t - 1; n >= 0; n--) e[n].rv = /** @type {number} */
    so.pop();
}
function $a(e, t, n, i) {
  var a = e.deps, s = zr - Mt, o = e.dv;
  if ((e.f & qe) === 0) {
    if ((t & _e) !== 0 && Vt) {
      nu(a, s, t, n, i);
      return;
    }
    if ((t & _e) !== 0 && Gt === null && Er !== null && Er.next !== null && $f(
      /** @type {Derived} */
      e,
      t
    ), Ie === null && Gt === null && o !== null && s === a?.length && e.edges === a && (t & (Rt | Fr)) === 0) {
      for (var f = 0; f < s; f++) o[f] = a[f].wv;
      o.length !== s && (o.length = s), (t & _e) !== 0 && _o(
        /** @type {Derived} */
        e,
        n,
        i
      );
      return;
    }
    Qf(e, t, s, n, i);
  }
}
function _o(e, t, n) {
  var i = e.f & ~It;
  (n || (i & At) !== 0 || !e.equals(t)) && (e.v = t, e.wv = na(!0), i = n ? i | At : i & ~At), e.f = i, Sn(e);
}
function Qf(e, t, n, i, a) {
  var s = Zf(t), o = e.deps, f = o, v = ta();
  (Ie !== null || v !== o?.length) && (f = v === 0 ? Ie : (
    /** @type {Value[]} */
    o.slice(0, v).concat(Ie ?? [])
  ));
  for (var _ = (!s && Gt === null ? e.dv : cn) ?? [], c, d = 0; d < n; d++) _[d] = /** @type {Value[]} */
  f[d].wv;
  _.length !== n && (_.length = n);
  var w = s || go(e), y = Uf() && (e.f & St) !== 0, k = e.edges;
  if (s && k !== null) {
    if (Ie !== null) {
      e.edges = k = k.slice();
      for (c of Ie)
        Yr.call(k, c) || (k.push(c), y && (c.reactions ??= []).push(e));
    }
  } else if (!w && k === o) {
    if (k !== null)
      for (d = v; d < k.length; d++) ri(e, k[d]);
    if (y && Ie !== null)
      for (c of Ie) (c.reactions ??= []).push(e);
    e.edges = f;
  } else {
    var M = new Set(f);
    if (w)
      for (var g = Er; g !== null; g = g.next)
        for (c of g.records?.get(e)?.deps ?? []) M.add(c);
    var T = w ? Array.from(M) : f;
    for (c of k ?? [])
      M.delete(c) || ri(e, c);
    if (y)
      for (c of M) (c.reactions ??= []).push(e);
    e.edges = T;
  }
  if (s) {
    var C = (
      /** @type {Batch} */
      ze
    );
    (C.records ??= /* @__PURE__ */ new Map()).set(
      e,
      (t & _e) !== 0 ? {
        deps: f,
        dv: _,
        v: i,
        e: a,
        wv: eu(
          /** @type {Derived} */
          e
        ),
        ac: qr
      } : { deps: f, dv: _, ac: qr }
    );
  } else
    e.deps = f, e.dv = _, (t & _e) !== 0 && (_o(
      /** @type {Derived} */
      e,
      i,
      a
    ), ze?.records?.delete(e));
}
function $f(e, t) {
  var n = e.dv;
  if (
    // no valid run, or one that doesn't depend on anything — which is only run again if it was invalidated
    !(n === null || n.length === 0 || // an assigned value isn't a run, see `get_view`
    (t & It) !== 0)
  )
    for (var i, a = Er; a !== null; a = a.next)
      a !== ze && !a.records?.has(e) && (i ??= {
        deps: e.deps,
        dv: n.slice(),
        v: e.v,
        wv: e.wv,
        e: (t & At) !== 0
      }, (a.records ??= /* @__PURE__ */ new Map()).set(e, i));
}
function eu(e, t, n, i) {
  return e.wv;
}
function po(e, t) {
  if (e.deps = t.deps, e.dv = (e.f & _e) !== 0 ? t.dv.slice() : t.dv, (e.f & _e) !== 0) {
    var n = (
      /** @type {Derived} */
      e
    );
    n.v = t.v, n.wv = /** @type {number} */
    t.wv, n.f = (t.e ? n.f | At : n.f & ~At) & ~It, Sn(n);
  }
  e.ac = t.ac ?? null, t.ac = null;
}
function go(e) {
  for (var t = Er; t !== null; t = t.next)
    if (t.records?.has(e)) return !0;
  return !1;
}
function tu(e) {
  var t = e.edges, n = e.deps;
  if (!(t === n || go(e))) {
    for (
      var i of
      /** @type {Value[]} */
      t
    )
      (n === null || !Yr.call(n, i)) && ri(e, i);
    e.edges = n;
  }
}
function mo(e, t) {
  var n = e.reactions ??= [];
  Yr.call(n, t) || n.push(t);
}
function ri(e, t) {
  let n = t.reactions;
  if (n !== null) {
    var i = bl.call(n, e);
    if (i !== -1) {
      var a = n.length - 1;
      a === 0 ? n = t.reactions = null : (n[i] = n[a], n.pop());
    }
  }
  if (n === null && (t.f & _e) !== 0 && // Destroying a child effect while updating a parent effect can cause a dependency to appear
  // to be unused, when in fact it is used by the currently-updating parent. Checking `new_deps`
  // allows us to skip the expensive work of disconnecting and immediately reconnecting it
  (Ie === null || !Yr.call(Ie, t))) {
    var s = (
      /** @type {Derived} */
      t
    );
    (s.f & St) !== 0 && (s.f ^= St), s.v !== nt && Sn(s), of(s), aa(s);
  }
}
function aa(e) {
  var t = e.edges;
  if (t !== null)
    for (var n = 0; n < t.length; n++)
      ri(e, t[n]);
}
function bn(e) {
  var t = e.f;
  if ((t & qe) === 0) {
    ct(e, 0);
    var n = pe;
    pe = e;
    try {
      if ((t & (Rt | Nl)) !== 0 ? Ff(e) : $i(e), Zs(e), (e.f & qe) !== 0) return;
      var i = ho(e);
      e.teardown = typeof i == "function" ? i : null, (t & (Tt | xt)) === 0 && (e.wv = gn);
      var a;
    } finally {
      pe = n;
    }
  }
}
async function kt() {
  await Promise.resolve(), df();
}
function r(e) {
  var t = e.f, n = (t & _e) !== 0, i = !1, a = null, s = !1;
  if (ve !== null && !Kt) {
    var o = pe !== null && (pe.f & qe) !== 0;
    if (!o && (Ft === null || !Ft.has(e))) {
      i = n && (e.f & St) === 0 && (ve.f & St) !== 0;
      var f = ve.deps;
      if ((ve.f & _n) !== 0)
        e.rv < Mt && (Mt !== 1 && so.push(e.rv), e.rv = zr++, Ie !== null ? Ie.push(e) : (f === null || f[e.rv - Mt] !== e) && (Ie = [e])), s = !0;
      else {
        a = ve;
        var v = ve.edges;
        (v === null || !Yr.call(v, e)) && (ve.edges = v === null ? [e] : [...v, e]), mo(e, ve);
      }
    }
  }
  if (Vt) {
    var _ = wo(e);
    if (_ !== void 0) {
      if (_.e) throw _.v;
      return _.v;
    }
  }
  var c;
  if (n) {
    var d = (
      /** @type {Derived} */
      e
    ), w = (t & hr) === 0 && d.edges === null;
    if (i && (d.f |= St), (t & St) === 0 && !w) {
      var y = mn === 0;
      y && (mn = 1, ti = Zi());
      try {
        Gt === null && Yn(d);
      } finally {
        y && Xf(), i && (Ls(d), bo(d));
      }
    } else
      Yn(d);
    if (c !== void 0 && s) {
      var k = e.rv - Mt, M = cn ??= new Array(k + 1), g = M[k];
      g === void 0 ? M[k] = c.wv : g !== c.wv && (M[k] = -1);
    }
  }
  if (a !== null && ru(a, e, c === void 0 ? e.wv : c.wv), c !== void 0 && c !== e) {
    if (c.e) throw c.v;
    return c.v;
  }
  if ((e.f & At) !== 0)
    throw e.v;
  return e.v;
}
function ru(e, t, n) {
  var i = uo(e), a = i.deps;
  i.dv !== null && (a === null || !Yr.call(a, t)) && (i.deps = a === null ? [t] : [...a, t], i.dv.push(n));
}
function bo(e) {
  if (e.f |= St, e.edges !== null)
    for (const t of e.edges)
      mo(t, e), (t.f & _e) !== 0 && (t.f & St) === 0 && (Ls(
        /** @type {Derived} */
        t
      ), bo(
        /** @type {Derived} */
        t
      ));
}
function nu(e, t, n, i, a) {
  for (var s = 0, o = ta(), f = 0; f < t; f++) {
    var v = f < o ? (
      /** @type {Value[]} */
      e[f]
    ) : (
      /** @type {Value[]} */
      Ie[f - o]
    );
    s = Math.max(s, yo(v));
  }
  io = {
    v: i,
    wv: s,
    e: a,
    assigned: (n & It) !== 0
  };
}
function wo(e) {
  var t = e.wv > ui ? void 0 : De?.reverted_values.get(e);
  if ((e.f & _e) === 0) return t;
  var n = (
    /** @type {Derived} */
    e
  ), i = (De ?? Xn()).derived_cache ??= /* @__PURE__ */ new Map(), a = i.get(n);
  if (a !== void 0) return a;
  var s = t ?? Gt?.get(n), o = s === void 0 ? (n.f & It) !== 0 : s.assigned, f = s === void 0 && !o ? n.dv : null, v = n.deps ?? [], _ = o || f !== null, c = f?.length ?? v.length;
  s ??= {
    v: n.v,
    wv: n.wv,
    e: (n.f & At) !== 0,
    assigned: (n.f & It) !== 0
  };
  for (var d = 0; _ && d < c; d++) {
    var w = yo(v[d]);
    _ = f === null ? w <= s.wv : w === f[d];
  }
  return _ ? a = s : (Yi(n), a = io, s.wv < a.wv && !s.e && !a.e && n.equals.call(s, a.v) && (a.wv = s.wv)), i.set(n, a), a;
}
function yo(e) {
  return (wo(e) ?? Gt?.get(e) ?? e).wv;
}
function Xr(e) {
  var t = Kt;
  try {
    return Kt = !0, e();
  } finally {
    Kt = t;
  }
}
const iu = ["touchstart", "touchmove"];
function au(e) {
  return iu.includes(e);
}
const sn = /* @__PURE__ */ Symbol("events"), Gn = /* @__PURE__ */ Symbol("propagation stopped at"), ko = /* @__PURE__ */ new Set(), ji = /* @__PURE__ */ new Set();
function su(e, t, n, i = {}) {
  function a(...s) {
    var o = (
      /** @type {Event} */
      s[0]
    );
    if (i.capture || zi.call(t, o), i.capture || o[Gn] !== t)
      return ro(() => n?.call(this, o));
  }
  return Ws(t, e, a, i), a;
}
function Oe(e, t, n, i, a) {
  var s = { capture: i, passive: a }, o = su(e, t, n, s);
  // if there's a renderer we will never add to body, window or document.
  (t === document.body || // @ts-ignore
  t === window || // @ts-ignore
  t === document || // Firefox has quirky behavior, it can happen that we still get "canplay" events when the element is already removed
  t instanceof HTMLMediaElement) && Js(() => {
    Pf(t, e, o, s);
  });
}
function P(e, t, n) {
  (t[sn] ??= {})[e] = n;
}
function Lr(e) {
  for (var t = 0; t < e.length; t++)
    ko.add(e[t]);
  for (var n of ji)
    n(e);
}
const Hn = /* @__PURE__ */ new Map();
function ou(e) {
  var t = /* @__PURE__ */ new Set(), n = (i) => {
    for (var a = 0; a < i.length; a++) {
      var s = i[a];
      if (!t.has(s)) {
        t.add(s);
        var o = au(s);
        for (const _ of [e, document]) {
          var f = Hn.get(_);
          f === void 0 && (f = /* @__PURE__ */ new Map(), Hn.set(_, f));
          var v = f.get(s);
          v === void 0 ? (_.addEventListener(s, zi, { passive: o }), f.set(s, 1)) : f.set(s, v + 1);
        }
      }
    }
  };
  return n(ii(ko)), ji.add(n), () => {
    for (var i of t)
      for (const o of [e, document]) {
        var a = (
          /** @type {Map<string, number>} */
          Hn.get(o)
        ), s = (
          /** @type {number} */
          a.get(i)
        );
        --s == 0 ? (o.removeEventListener(i, zi), a.delete(i), a.size === 0 && Hn.delete(o)) : a.set(i, s);
      }
    ji.delete(n);
  };
}
let Si = null, Ti = !1;
function zi(e) {
  var t = this, n = e.cancelBubble;
  if (!(n && e[Gn] === t)) {
    n || delete e[Gn];
    var i = (
      /** @type {Node} */
      t.ownerDocument
    ), a = e.type, s = e.composedPath?.() || [], o = (
      /** @type {null | Element} */
      s[0] || e.target
    );
    Si = e, Ti || (Ti = !0, setTimeout(() => {
      Ti = !1, Si = null;
    }));
    var f = 0, v = Si === e && e[sn];
    if (v) {
      var _ = s.indexOf(v);
      if (_ !== -1 && (t === document || t === /** @type {any} */
      window)) {
        e[sn] = t;
        return;
      }
      var c = s.indexOf(t);
      if (c === -1)
        return;
      _ <= c && (f = _);
    }
    if (o = /** @type {Element} */
    s[f] || e.target, o !== t) {
      bs(e, "currentTarget", {
        configurable: !0,
        get() {
          return o || i;
        }
      });
      var d = ve, w = pe;
      Jt(null), pr(null);
      try {
        for (var y, k = []; o !== null && o !== t; ) {
          try {
            var M = o[sn]?.[a];
            M != null && (!/** @type {any} */
            o.disabled || // DOM could've been updated already by the time this is reached, so we check this as well
            // -> the target could not have been disabled because it emits the event in the first place
            e.target === o) && M.call(o, e);
          } catch (g) {
            y ? k.push(g) : y = g;
          }
          if (e.cancelBubble) {
            n || (e[Gn] = t);
            break;
          }
          f++, o = f < s.length ? (
            /** @type {Element} */
            s[f]
          ) : null;
        }
        if (y) {
          for (let g of k)
            queueMicrotask(() => {
              throw g;
            });
          throw y;
        }
      } finally {
        o = null, e[sn] = t, delete e.currentTarget, Jt(d), pr(w);
      }
    }
  }
}
const lu = (
  // We gotta write it like this because after downleveling the pure comment may end up in the wrong location
  globalThis?.window?.trustedTypes && /* @__PURE__ */ globalThis.window.trustedTypes.createPolicy("svelte-trusted-html", {
    /** @param {string} html */
    createHTML: (e) => e
  })
);
function fu(e) {
  return (
    /** @type {string} */
    lu?.createHTML(e) ?? e
  );
}
function xo(e) {
  var t = Tf("template");
  return Bf(t, fu(e.replaceAll("<!>", "<!---->"))), t.content;
}
function wn(e, t) {
  var n = (
    /** @type {Effect} */
    pe
  );
  n.nodes === null && (n.nodes = { start: e, end: t, a: null, t: null });
}
// @__NO_SIDE_EFFECTS__
function S(e, t) {
  var n = (t & Hl) !== 0, i, a = !e.startsWith("<!>");
  return () => {
    i === void 0 && (i = xo(a ? e : "<!>" + e), n || (i = /** @type {TemplateNode} */
    /* @__PURE__ */ Cr(i)));
    var s = (
      /** @type {TemplateNode} */
      Gs(i, !0)
    );
    if (n) {
      var o = (
        /** @type {TemplateNode} */
        /* @__PURE__ */ Cr(s)
      ), f = (
        /** @type {TemplateNode} */
        zs(s)
      );
      wn(o, f);
    } else
      wn(s, s);
    return s;
  };
}
// @__NO_SIDE_EFFECTS__
function uu(e, t, n = "svg") {
  var i = !e.startsWith("<!>"), a = `<${n}>${i ? e : "<!>" + e}</${n}>`, s;
  return () => {
    if (!s) {
      var o = (
        /** @type {DocumentFragment} */
        xo(a)
      ), f = (
        /** @type {Element} */
        /* @__PURE__ */ Cr(o)
      );
      s = /** @type {Element} */
      /* @__PURE__ */ Cr(f);
    }
    var v = (
      /** @type {TemplateNode} */
      Gs(s, !0)
    );
    return wn(v, v), v;
  };
}
// @__NO_SIDE_EFFECTS__
function cu(e, t) {
  return /* @__PURE__ */ uu(e, t, "svg");
}
function Zt(e = "") {
  {
    var t = xf(e + "");
    return wn(t, t), t;
  }
}
function er() {
  var e = ei(), t = Nf(""), n = Wr();
  return _r(e, t), _r(e, n), wn(t, n), e;
}
function b(e, t) {
  e !== null && ai(
    e,
    /** @type {Node} */
    t
  );
}
var vu = Kr | xn;
class du {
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
  constructor(t, n, i, a) {
    this.#r = t, this.#e = n, this.#n = (s) => {
      var o = (
        /** @type {Effect} */
        pe
      );
      o.b = this, o.f |= ks, i(s);
    }, this.parent = /** @type {Effect} */
    pe.b, this.transform_error = a ?? this.parent?.transform_error ?? ((s) => s), this.#i = li(() => {
      this.#_();
    }, vu);
  }
  #b() {
    try {
      this.#a = vr(() => this.#n(this.#r));
    } catch (t) {
      this.error(t);
    }
  }
  /**
   * @param {unknown} error The deserialized error from the server's hydration comment
   */
  #c(t) {
    const n = this.#e.failed, { reset: i, invoke_onerror: a } = this.#h(t);
    Wi(a), n && (this.#s = vr(() => {
      n(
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
    var n = !1, i = !1;
    const a = () => {
      if (!this.#v()) {
        if (n) {
          Ul();
          return;
        }
        n = !0, i && ef(), this.#s !== null && Jr(this.#s, () => {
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
          oi(o, this.#i && this.#i.parent);
        }
    } };
  }
  #v() {
    return (this.#i.f & (qe | hn)) !== 0;
  }
  #w() {
    this.#e.pending;
  }
  #_() {
    try {
      this.local_pending_count = 0, this.#a = vr(() => {
        this.#n(this.#r);
      });
      const i = Gr ? this.#e.pending : void 0;
      var t = Wt.ensure(), n;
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
    var n = pe, i = ve, a = vt;
    pr(this.#i), Jt(this.#i), Vn(this.#i.ctx);
    try {
      return Wt.ensure().with_view(t);
    } finally {
      pr(n), Jt(i), Vn(a);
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
    this.is_pending = !1, this.#t && Jr(this.#t, () => {
      this.#t = null;
    }), this.#o && (ai(this.#r, this.#o), this.#o = null);
  }
  /**
   * @param {Effect[]} queue
   */
  queue_effects(t) {
    for (const n of this.#u)
      ct(n, Ae), t.push(n);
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
function B(e, t) {
  var n = t == null ? "" : typeof t == "object" ? `${t}` : t;
  n !== /** @type {any} */
  (e[Bi] ??= Fs(e)) && (e[Bi] = n, Mf(e, `${n}`));
}
function hu(e, t) {
  return _u(e, t);
}
function _u(e, t) {
  return pu(e, t);
}
function pu(e, { target: t, anchor: n, props: i = {}, events: a, context: s, intro: o = !0, transformError: f, renderer: v }) {
  var _ = void 0, c = Kf(() => {
    var d = n ?? /** @type {Text} */
    _r(
      /** @type {Node} */
      t,
      Wr()
    );
    new du(
      /** @type {TemplateNode} */
      d,
      {
        pending: () => {
        }
      },
      (y) => {
        Ir({});
        var k = (
          /** @type {ComponentContext} */
          vt
        );
        s && (k.c = s), a && (i.$$events = a), _ = e(y, i) || Ji(), Dr();
      },
      f
    );
    var w = v ? null : ou(
      /** @type {EventTarget} */
      t
    );
    return () => {
      if (w?.(), d !== n) {
        var y = Us(
          /** @type {Node} */
          d
        );
        y && Cf(
          y,
          /** @type {ChildNode} */
          d
        );
      }
    };
  });
  return gu.set(_, c), _;
}
let gu = /* @__PURE__ */ new WeakMap();
class So {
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
  constructor(t, n = !0) {
    this.anchor = t, this.#i = n, this.#a = Ds;
  }
  /**
   * @param {Effect | null} block The controlling block for deferred commits
   * @param {Batch} batch
   */
  #s(t, n) {
    if (this.#r.has(n)) {
      if (t && n.is_skipped(t)) {
        ct(t, Ae), this.#o(n);
        return;
      }
      var i = (
        /** @type {Key} */
        this.#r.get(n)
      ), a = this.#l.get(i);
      if (a)
        dr(a), this.#n.delete(i);
      else {
        var s = this.#e.get(i);
        s && (this.#l.set(i, s.effect), this.#e.delete(i), Ks(
          /** @type {ChildNode} */
          zs(s.fragment)
        ), ai(this.anchor, s.fragment), a = s.effect, a.f &= ~He, dr(a));
      }
      this.#o(n);
      for (const [o, f] of this.#l) {
        if (o === i || this.#n.has(o)) continue;
        const v = () => {
          if (Array.from(this.#r.values()).includes(o)) {
            var c = ei();
            to(f, c), f.f |= He, dr(f), _r(c, Wr()), this.#e.set(o, { effect: f, fragment: c });
          } else
            Ot(f);
          this.#n.delete(o), this.#l.delete(o);
        };
        this.#i || !a ? (this.#n.add(o), Jr(f, v, !1)) : v();
      }
    }
  }
  /**
   * @param {Batch} batch
   */
  #o = (t) => {
    for (const i of this.#r.keys())
      (i === t || !i.linked) && this.#r.delete(i);
    const n = Array.from(this.#r.values());
    for (const [i, a] of this.#e)
      n.includes(i) || (Ot(a.effect), this.#e.delete(i));
  };
  /**
   *
   * @param {any} key
   * @param {null | ((target: TemplateNode) => void)} fn
   */
  ensure(t, n) {
    var i = (
      /** @type {Batch} */
      Ee
    ), a = Hs();
    if (n && !this.#l.has(t) && !this.#e.has(t))
      if (a) {
        var s = ei(), o = Wr();
        _r(s, o);
        var f = vr(() => n(o));
        f.f |= He, i.unskip_new_effect(f), this.#e.set(t, { effect: f, fragment: s });
      } else
        this.#l.set(
          t,
          vr(() => n(this.anchor))
        );
    if (this.#r.set(i, t), a || Gr) {
      for (const [_, c] of this.#l)
        _ === t ? i.unskip_effect(c) : i.skip_effect(c);
      for (const [_, c] of this.#e)
        _ === t ? i.unskip_effect(c.effect) : i.skip_effect(c.effect);
      this.#t ??= this.#s.bind(this, pe), i.oncommit(this.#t), i.ondiscard(this.#o);
    } else if (this.#s(null, i), i !== null && i.has_skipped_branches) {
      var v = this.#l.get(t);
      v !== void 0 && i.unskip_effect(v);
    }
  }
}
function L(e, t, n = !1) {
  var i = new So(e), a = n ? Kr : 0;
  function s(o, f) {
    i.ensure(o, f);
  }
  li(() => {
    var o = !1;
    t((f, v = 0) => {
      o = !0, s(v, f);
    }), o || s(-1, null);
  }, a);
}
const mu = /* @__PURE__ */ Symbol("NaN");
function es(e, t, n) {
  var i = new So(e);
  li(() => {
    var a = t();
    a !== a && (a = /** @type {any} */
    mu), i.ensure(a, n);
  });
}
function yt(e) {
  return typeof e == "object" ? bu(e) : e ?? "";
}
const ts = /[ \t\n\r\f\v\u00a0\ufeff]+/;
function bu(e) {
  var t = [], n = /* @__PURE__ */ new Map();
  function i(o) {
    var f = t.length;
    if (t.push(o), !ts.test(o)) {
      var v = n.get(o);
      v ? v.push(f) : n.set(o, [f]);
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
      } else if (Ar(o))
        for (var v = 0; v < o.length; v++)
          s(o[v]);
      else if (typeof o == "object")
        for (var _ in o) {
          var c = o[_];
          if (c && _)
            s(_);
          else if (c === !1)
            for (var d of _.split(ts)) {
              var w = n.get(d);
              if (w) {
                n.delete(d);
                for (var y of w)
                  y < t.length - 2 ? t[y] = t[y + 1] = "" : (a(), a());
              }
            }
        }
    }
  }
  return s(e), t.join("");
}
function wu(e, t, n) {
  var i = e == null ? "" : "" + e;
  return i === "" ? null : i;
}
function rs(e, t = !1) {
  var n = t ? " !important;" : ";", i = "";
  for (var a of Object.keys(e)) {
    var s = e[a];
    s != null && s !== "" && (i += " " + a + ": " + s + n);
  }
  return i;
}
function yu(e, t) {
  if (t) {
    var n = "", i, a;
    return Array.isArray(t) ? (i = t[0], a = t[1]) : i = t, i && (n += rs(i)), a && (n += rs(a, !0)), n = n.trim(), n === "" ? null : n;
  }
  return String(e);
}
function Nt(e, t) {
  return t;
}
function ku(e, t, n) {
  for (var i = [], a = t.length, s, o = 0; o < a; o++) {
    let c = t[o];
    Jr(
      c,
      () => {
        if (s) {
          if (s.pending.delete(c), s.done.add(c), s.pending.size === 0) {
            var d = (
              /** @type {Set<EachOutroGroup>} */
              e.outrogroups
            );
            Ui(e, ii(s.done)), d.delete(s), d.size === 0 && (e.outrogroups = null);
          }
        } else
          i.push(c);
      },
      !1
    );
  }
  if (i.length === a) {
    var f = n !== null && e.pending.size === 0;
    if (f) {
      var v = (
        /** @type {Element} */
        n
      ), _ = (
        /** @type {Element} */
        Us(v)
      );
      Sf(_), _r(_, v), e.items.clear();
    }
    Ui(e, t, !f);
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
function To(e) {
  var t = /* @__PURE__ */ new Set();
  for (const n of e.pending.values())
    for (const i of n)
      t.add(
        /** @type {EachItem} */
        e.items.get(i).e
      );
  return t;
}
function Ui(e, t, n = !0) {
  for (var i = e.pending.size > 0 ? To(e) : void 0, a = 0; a < t.length; a++) {
    var s = t[a];
    if (i?.has(s)) {
      s.f |= He;
      const o = ei();
      to(s, o), dr(s), s !== e.effect.last && (Pt(e, s.prev, s.next), Pt(e, e.effect.last, s), Pt(e, s, null));
    } else
      Ot(t[a], n);
  }
}
function xu(e, t) {
  if (e.outrogroups !== null) {
    for (const n of e.outrogroups)
      if (n.pending.has(t) || n.done.has(t)) return !0;
  }
  return !1;
}
var ns = /* @__PURE__ */ new WeakMap(), is = {};
function as() {
  var e = ns.get(is);
  if (e) return e;
  var t = Wr();
  return ns.set(is, t), t;
}
function it(e, t, n, i, a, s = null) {
  var o = e, f = /* @__PURE__ */ new Map(), v = (t & Ts) !== 0;
  if (v) {
    var _ = (
      /** @type {Element} */
      e
    );
    o = /** @type {Text} */
    _r(_, Wr());
  }
  var c = null, d = /* @__PURE__ */ Vi(() => {
    var N = n();
    return (
      /** @type {V[]} */
      Ar(N) ? N : N == null ? [] : ii(N)
    );
  }), w = /* @__PURE__ */ new Map(), y = 0;
  function k(N) {
    if ((C.effect.f & qe) === 0 && (C.pending.delete(N), y !== 1)) {
      var Y = r(d);
      C.fallback = c, Su(C, Y, o, t, i), c !== null && (Y.length === 0 ? (c.f & He) === 0 ? dr(c) : (c.f ^= He, on(c, null, o)) : Jr(c, () => {
        c = null;
      })), g();
    }
  }
  function M(N) {
    C.pending.delete(N), (C.effect.f & qe) === 0 && g();
  }
  function g() {
    for (var N, Y = C.effect.last; Y !== null; ) {
      var X = Y.prev;
      if ((Y.f & Tt) !== 0 && Y !== c) {
        if ((Y.f & He) === 0) break;
        N ??= To(C), !N.has(Y) && !xu(C, Y) && Ot(Y);
      }
      Y = X;
    }
  }
  var T = li(() => {
    for (var N = ++y === 1, Y = (
      /** @type {V[]} */
      r(d)
    ), X = Y.length, ge = /* @__PURE__ */ new Set(), A = (
      /** @type {Batch} */
      Ee
    ), Z = Hs() || Gr, $ = 0; $ < X; $ += 1) {
      var de = Y[$], ke = i(de, $), V = N ? null : f.get(ke);
      V ? (V.v && Hi(V.v, de), V.i && Hi(V.i, $), Z && A.unskip_effect(V.e)) : (V = Tu(
        f,
        N ? o : as(),
        de,
        ke,
        $,
        a,
        t,
        n
      ), N || (V.e.f |= He), Z && A.unskip_new_effect(V.e), f.set(ke, V)), ge.add(ke);
    }
    if (X === 0 && s && !c && (N ? c = vr(() => s(o)) : (c = vr(() => s(as())), c.f |= He, Z && A.unskip_new_effect(c))), Z && c !== null && (X === 0 ? A.unskip_effect(c) : A.skip_effect(c)), X > ge.size && Gl(), !N || Z) {
      if (w.set(A, ge), Z) {
        if (f.size !== ge.size)
          for (const [Q, te] of f)
            ge.has(Q) || A.skip_effect(te.e);
        A.oncommit(k), A.ondiscard(M);
      } else if (k(A), A !== null && A.has_skipped_branches) {
        for (const Q of ge) {
          var Ce = f.get(Q);
          Ce !== void 0 && A.unskip_effect(Ce.e);
        }
        X === 0 && c !== null && A.unskip_effect(c);
      }
    }
    r(d);
  }), C = { effect: T, flags: t, items: f, pending: w, outrogroups: null, fallback: c };
}
function rn(e) {
  for (; e !== null && (e.f & Tt) === 0; )
    e = e.next;
  return e;
}
function Su(e, t, n, i, a) {
  var s = (i & Dl) !== 0, o = t.length, f = e.items, v = rn(e.effect.first), _, c = null, d, w = [], y = [], k, M, g, T;
  if (s)
    for (T = 0; T < o; T += 1)
      k = t[T], M = a(k, T), g = /** @type {EachItem} */
      f.get(M).e, (g.f & He) === 0 && (g.nodes?.a?.measure(), (d ??= /* @__PURE__ */ new Set()).add(g));
  for (T = 0; T < o; T += 1) {
    if (k = t[T], M = a(k, T), g = /** @type {EachItem} */
    f.get(M).e, e.outrogroups !== null)
      for (const ke of e.outrogroups)
        ke.pending.delete(g), ke.done.delete(g);
    if ((g.f & at) !== 0 && (dr(g), s && (g.nodes?.a?.unfix(), (d ??= /* @__PURE__ */ new Set()).delete(g))), (g.f & He) !== 0)
      if (g.f ^= He, s && g.nodes?.a?.unfix(), g === v)
        on(g, null, n), dr(g);
      else {
        var C = c ? c.next : v;
        g === e.effect.last && (e.effect.last = g.prev), g.prev && (g.prev.next = g.next), g.next && (g.next.prev = g.prev), Pt(e, c, g), Pt(e, g, C), on(g, C, n), dr(g), c = g, w = [], y = [], v = rn(c.next);
        continue;
      }
    if (g !== v) {
      if (_ !== void 0 && _.has(g)) {
        if (w.length < y.length) {
          var N = y[0], Y;
          c = N.prev;
          var X = w[0], ge = w[w.length - 1];
          for (Y = 0; Y < w.length; Y += 1)
            on(w[Y], N, n);
          for (Y = 0; Y < y.length; Y += 1)
            _.delete(y[Y]);
          Pt(e, X.prev, ge.next), Pt(e, c, X), Pt(e, ge, N), v = N, c = ge, T -= 1, w = [], y = [];
        } else
          _.delete(g), on(g, v, n), Pt(e, g.prev, g.next), Pt(e, g, c === null ? e.effect.first : c.next), Pt(e, c, g), c = g;
        continue;
      }
      for (w = [], y = []; v !== null && v !== g; )
        (_ ??= /* @__PURE__ */ new Set()).add(v), y.push(v), v = rn(v.next);
      if (v === null)
        continue;
    }
    (g.f & He) === 0 && w.push(g), c = g, v = rn(g.next);
  }
  if (e.outrogroups !== null) {
    for (const ke of e.outrogroups)
      ke.pending.size === 0 && (Ui(e, ii(ke.done)), e.outrogroups?.delete(ke));
    e.outrogroups.size === 0 && (e.outrogroups = null);
  }
  if (v !== null || _ !== void 0) {
    var A = [];
    if (_ !== void 0)
      for (g of _)
        (g.f & at) === 0 && A.push(g);
    for (; v !== null; )
      (v.f & (at | He)) === 0 && v !== e.fallback && A.push(v), v = rn(v.next);
    var Z = A.length;
    if (Z > 0) {
      var $ = (i & Ts) !== 0 && o === 0 ? n : null;
      if (s) {
        for (T = 0; T < Z; T += 1) {
          var de = A[T].nodes?.a;
          de?.measure(), de?.capture_size();
        }
        for (T = 0; T < Z; T += 1) A[T].nodes?.a?.set_position();
        for (T = 0; T < Z; T += 1) A[T].nodes?.a?.set_transform();
      }
      ku(e, A, $);
    }
  }
  s && Wi(() => {
    if (d !== void 0)
      for (g of d)
        g.nodes?.a?.apply();
  });
}
function Tu(e, t, n, i, a, s, o, f) {
  var v = (o & Al) !== 0 ? (o & Ll) === 0 ? /* @__PURE__ */ yf(n, !1, !1) : Qn(n) : null, _ = (o & Il) !== 0 ? Qn(a) : null;
  return {
    v,
    i: _,
    e: vr(() => (s(t, v ?? n, _ ?? a, f), () => {
      e.delete(i);
    }))
  };
}
function on(e, t, n) {
  if (e.nodes)
    for (var i = e.nodes.start, a = e.nodes.end, s = t && (t.f & He) === 0 ? (
      /** @type {EffectNodes} */
      t.nodes.start
    ) : n; i !== null; ) {
      var o = (
        /** @type {TemplateNode} */
        /* @__PURE__ */ Tn(i)
      );
      if (ai(s, i), i === a)
        return;
      i = o;
    }
}
function Pt(e, t, n) {
  t === null ? e.effect.first = n : t.next = n, n === null ? e.effect.last = t : n.prev = t;
}
function ft(e, t, n, i, a, s) {
  var o = (
    /** @type {any} */
    e[Di]
  );
  if (o !== n || o === void 0 || // for edge case of `class={undefined}`
  // custom renderers only deal in attributes, so rather than toggling individual classes
  // (which would mean editing the `class` attribute), always set the whole thing
  Gi) {
    var f = wu(n);
    f == null ? si(e, "class") : e.className = f, e[Di] = n;
  }
  return s;
}
function Ni(e, t = {}, n, i) {
  for (var a in n) {
    var s = n[a];
    t[a] !== s && (n[a] == null ? Of(
      /** @type {HTMLElement} */
      e,
      a
    ) : Rf(
      /** @type {HTMLElement} */
      e,
      a,
      s,
      i
    ));
  }
}
function nn(e, t, n, i) {
  var a = (
    /** @type {any} */
    e[Li]
  );
  if (a !== t || Gi) {
    var s = yu(t, i);
    s == null ? si(e, "style") : Hf(
      /** @type {HTMLElement} */
      e,
      s
    ), e[Li] = t;
  } else i && (Array.isArray(i) ? (Ni(e, n?.[0], i[0]), Ni(e, n?.[1], i[1], "important")) : Ni(e, n, i));
  return i;
}
function Nu(e, t) {
  t ? Lf(e, "selected") || qs(e, "selected", "") : si(e, "selected");
}
function Eu(e, t) {
  var n = e.__defaultValue, i = e.multiple, a = i ? n ?? [] : null;
  if (!(i && !Ar(a))) {
    e.selectedIndex;
    for (var s of e.options) {
      var o = Ur(s);
      Nu(
        s,
        i ? no(
          /** @type {any[]} */
          a,
          o
        ) : Ps(o, n)
      );
    }
  }
}
function sa(e, t, n = !1) {
  if (e.multiple) {
    if (t == null)
      return;
    if (!Ar(t))
      return zl();
    for (var i of e.options)
      i.selected = no(t, Ur(i));
    return;
  }
  for (i of e.options) {
    var a = Ur(i);
    if (Ps(a, t)) {
      e.size > 1 && !i.selected ? e.selectedIndex = i.index : i.selected = !0;
      return;
    }
  }
  (!n || t !== void 0) && (e.selectedIndex = -1);
}
function vn(e) {
  var t = new MutationObserver((n) => {
    n.every(Cu) || ("__defaultValue" in e && Eu(e), "__value" in e && sa(e, e.__value));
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
  }), Js(() => {
    t.disconnect();
  });
}
function Wn(e, t, n = t) {
  var i = /* @__PURE__ */ new WeakSet(), a = !0;
  ea(e, "change", (s) => {
    var o = s ? "[selected]" : ":checked", f;
    if (e.multiple)
      f = [].map.call(e.querySelectorAll(o), Ur);
    else {
      var v = e.querySelector(o) ?? // will fall back to first non-disabled option if no option is selected
      e.querySelector("option:not([disabled])");
      f = v && Ur(v);
    }
    n(f), e.__value = f, Ee !== null && i.add(Ee);
  }), Xs(() => {
    var s = t();
    if (e === document.activeElement && i.has(
      /** @type {Batch} */
      ze
    )) {
      if (e.multiple && Ar(s))
        for (let f = 0; f < s.length; f++) s[f];
      return;
    }
    if (sa(e, s, a), a && s === void 0) {
      var o = e.querySelector(":checked");
      o !== null && (s = Ur(o), n(s));
    }
    e.__value = s, a = !1;
  });
}
function Ur(e) {
  return "__value" in e ? e.__value : e.value;
}
function Cu(e) {
  if (
    /** @type {Element} */
    e.target.closest("selectedcontent") !== null
  )
    return !0;
  if (e.type === "childList") {
    var t = [...e.addedNodes, ...e.removedNodes];
    return t.length > 0 && t.every((n) => n.nodeName === "SELECTEDCONTENT");
  }
  return !1;
}
const Mu = /* @__PURE__ */ Symbol("is custom element"), Au = /* @__PURE__ */ Symbol("is html");
function No(e, t) {
  var n = oa(e);
  n.value === (n.value = // treat null and undefined the same for the initial value
  t ?? void 0) || // Only skip when `value` is a string (e.g. `<input>` / `<textarea>`): numeric
  // getters like `progress.value` and `meter.value` return a clamped number (or `0`
  // when unset), so `element.value === value` can match even when the underlying
  // attribute is stale or missing.
  typeof t == "string" && /** @type {any} */
  e.value === t || Af(e, t);
}
function Iu(e, t) {
  var n = oa(e);
  n.checked !== (n.checked = // treat null and undefined the same for the initial value
  t ?? void 0) && If(e, t);
}
function he(e, t, n, i) {
  var a = oa(e), s = a[t];
  s !== (a[t] = n) && (n == null ? si(e, t) : typeof n != "string" && Du(e).has(t) ? e[t] = n : qs(e, t, n));
}
function oa(e) {
  return (
    /** @type {Record<string | symbol, unknown>} **/
    /** @type {any} */
    e[Ss] ??= {
      [Mu]: js(e).includes("-"),
      [Au]: e.namespaceURI === ql
    }
  );
}
var ss = /* @__PURE__ */ new Map();
function Du(e) {
  var t = Df(e, "is"), n = t || js(e), i = ss.get(n);
  if (i) return i;
  i = /* @__PURE__ */ new Set(), (!customElements || !(t || n.includes("-")) || customElements.get(t || n.toLowerCase())) && ss.set(n, i);
  for (var a, s = e, o = Element.prototype; o !== s; ) {
    a = wl(s);
    for (var f in a)
      a[f].set && // better safe than sorry, we don't want spread attributes to mess with HTML content
      f !== "innerHTML" && f !== "textContent" && f !== "innerText" && i.add(f);
    s = ws(s);
  }
  return i;
}
function yn(e, t, n = t) {
  var i = /* @__PURE__ */ new WeakSet();
  ea(e, "input", async (a) => {
    var s = a ? e.defaultValue : e.value;
    if (s = Ei(e) ? Ci(s) : s, n(s), Ee !== null && i.add(Ee), await kt(), s !== (s = t())) {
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
  Xr(t) == null && e.value && (n(Ei(e) ? Ci(e.value) : e.value), Ee !== null && i.add(Ee)), Qi(() => {
    var a = t();
    e === document.activeElement && i.has(
      /** @type {Batch} */
      ze
    ) || Ei(e) && a === Ci(e.value) || e.type === "date" && !a && !e.value || a !== e.value && (e.value = a ?? "");
  });
}
function ln(e, t, n = t) {
  ea(e, "change", (i) => {
    var a = i ? e.defaultChecked : e.checked;
    n(a);
  }), // If we are hydrating and the value has since changed,
  // then use the update value from the input instead.
  // If defaultChecked is set, then checked == defaultChecked
  Xr(t) == null && n(e.checked), Qi(() => {
    var i = t();
    e.checked = !!i;
  });
}
function Ei(e) {
  var t = e.type;
  return t === "number" || t === "range";
}
function Ci(e) {
  return e === "" ? null : +e;
}
function Mi(e, t) {
  return e === t || e?.[Sr] === t;
}
function Et(e = Ji(), t, n, i) {
  var a = (
    /** @type {ComponentContext} */
    vt.r
  ), s = (
    /** @type {Effect} */
    pe
  );
  return Xs(() => {
    var o, f;
    return Qi(() => {
      o = f, f = [], Xr(() => {
        Mi(n(...f), e) || (t(e, ...f), o && Mi(n(...o), e) && t(null, ...o));
      });
    }), () => {
      let v = s;
      for (; v !== a && v.parent !== null && v.parent.f & hn; )
        v = v.parent;
      const _ = () => {
        f && Mi(n(...f), e) && t(null, ...f);
      }, c = v.teardown;
      v.teardown = () => {
        _(), c?.();
      };
    };
  }), e;
}
let qn = !1;
function Lu(e) {
  var t = qn;
  try {
    return qn = !1, [e(), qn];
  } finally {
    qn = t;
  }
}
function ni(e, t, n, i) {
  var a = !0, s = (n & Rl) !== 0, o = (n & Ol) !== 0, f = (
    /** @type {V} */
    i
  ), v = !0, _ = (
    /** @type {Derived<V> | undefined} */
    void 0
  ), c = () => o && a ? (_ ??= /* @__PURE__ */ pn(
    /** @type {() => V} */
    i
  ), r(_)) : (v && (v = !1, f = o ? Xr(
    /** @type {() => V} */
    i
  ) : (
    /** @type {V} */
    i
  )), f);
  let d;
  if (s) {
    var w = Sr in e || Ml in e;
    d = Ut(e, t)?.set ?? (w && t in e ? (N) => e[t] = N : void 0);
  }
  var y, k = !1;
  s ? [y, k] = Lu(() => (
    /** @type {V} */
    e[t]
  )) : y = /** @type {V} */
  e[t], y === void 0 && i !== void 0 && (y = c(), d && (Xl(), d(y)));
  var M;
  if (M = () => {
    var N = (
      /** @type {V} */
      e[t]
    );
    return N === void 0 ? c() : (v = !0, N);
  }, (n & Pl) === 0)
    return M;
  if (d) {
    var g = e.$$legacy;
    return (
      /** @type {() => V} */
      (function(N, Y) {
        return arguments.length > 0 ? ((!Y || g || k) && d(Y ? M() : N), N) : M();
      })
    );
  }
  var T = ((n & Bl) !== 0 ? pn : Vi)(M);
  s && r(T);
  var C = (
    /** @type {Effect} */
    pe
  );
  return (
    /** @type {() => V} */
    (function(N, Y) {
      if (arguments.length > 0) {
        const X = Y ? r(T) : s ? Ct(N) : N;
        return p(T, X), f !== void 0 && (f = X), N;
      }
      return (C.f & qe) !== 0 ? T.v : r(T);
    })
  );
}
function Ki(e) {
  vt === null && Fl(), Vs(() => {
    const t = Xr(e);
    if (typeof t == "function") return (
      /** @type {() => void} */
      t
    );
  });
}
kf();
const Bu = "5";
typeof window < "u" && ((globalThis.__svelte ??= {}).v ??= /* @__PURE__ */ new Set()).add(Bu);
function Pu(e, t) {
  const n = new Map(t.filter((o) => o.Connected).flatMap((o) => (o.Buffers ?? []).map((f) => [f.ID, f]))), i = [];
  let a = 0, s = !1;
  for (const o of e) for (const f of o.Buffers ?? []) {
    a += f.Muted ? f.Highlights : f.Unread;
    const v = f.Private && !f.Muted ? f.Unread : f.Highlights;
    v && (s = !0);
    const _ = n.get(f.ID);
    !_ || !o.Connected || _.Target !== f.Target || _.Muted !== f.Muted || _.Private !== f.Private || v > (_.Private && !_.Muted ? _.Unread : _.Highlights) && i.push({ network: o.ID, buffer: f.ID, label: o.Name + " / " + f.Name, private: f.Private });
  }
  return { total: a, hot: s, alerts: i };
}
const Ru = ["base", "ink", "accent", "selection", "selected", "muted", "pink", "green", "amber", "blue", "purple", "cyan", "mode"];
function Ou(e) {
  const t = document.documentElement.style;
  for (const o of Ru)
    /^#[0-9a-f]{6}$/i.test(e[o]) && t.setProperty("--" + o, e[o]);
  const [n, i, a] = [1, 3, 5].map((o) => parseInt(e.base.slice(o, o + 2), 16)), s = n * 0.2126 + i * 0.7152 + a * 0.0722 > 128;
  t.colorScheme = s ? "light" : "dark", t.setProperty("--shade", s ? "96%" : "87%");
}
function Hu(e, t, n) {
  document.title = (e ? "(" + e + (t ? "!" : "") + ") " : "") + "Irkki";
  let i = document.querySelector("link[rel=icon]");
  i || (i = document.createElement("link"), i.rel = "icon", document.head.append(i));
  const a = e ? '<circle cx="24" cy="8" r="7" stroke="' + n.base + '" stroke-width="2" fill="' + (t ? n.pink : n.amber) + '"/>' : "", s = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="' + n.base + '"/><path d="M6 9l7 7-7 7m10 0h9" fill="none" stroke="' + n.accent + '" stroke-width="3"/>' + a + "</svg>", o = "data:image/svg+xml," + encodeURIComponent(s);
  i.href !== o && (i.href = o);
}
const la = {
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
function dn(e, t, n) {
  return Math.min(n, Math.max(t, Math.round(e)));
}
function qu(e) {
  const t = { ...la };
  for (const n of ["events", "typing", "previews", "remember"])
    typeof e[n] == "boolean" && (t[n] = e[n]);
  return ["Compact", "Normal", "Relaxed"].includes(e.density ?? "") && (t.density = e.density), ["Off", "Minutes", "Seconds"].includes(e.timestamps ?? "") && (t.timestamps = e.timestamps), Number.isFinite(e.font) && (t.font = dn(e.font, 12, 20)), Number.isFinite(e.buffers) && (t.buffers = dn(e.buffers, 156, 360)), Number.isFinite(e.members) && (t.members = dn(e.members, 106, 310)), t;
}
function ju() {
  try {
    return qu(JSON.parse(localStorage.getItem("irkki.display") ?? "{}"));
  } catch {
    return { ...la };
  }
}
function zu(e, t, n, i) {
  const a = e.findIndex((o) => o.buffer === t), s = a < 0 && n < 0 ? 0 : a;
  for (let o = 1; o <= e.length; o++) {
    const f = e[(s + n * o + e.length) % e.length];
    if (f.buffer !== t && (!i || f.unread || f.highlights)) return f;
  }
}
var Uu = /* @__PURE__ */ S("<option> </option>"), Ku = /* @__PURE__ */ S("<small>Opening a preview contacts the image host and reveals your IP address.</small>"), Fu = /* @__PURE__ */ S("<small>Allow notifications in your browser settings first.</small>"), Gu = /* @__PURE__ */ S('<label>Desktop alerts in this tab<input type="checkbox"/></label> <!>', 1), Wu = /* @__PURE__ */ S('<dialog class="settings" aria-label="Web settings" closedby="any"><header>Web settings<button class="push" aria-label="Close settings">×</button></header> <label>Message density <select><option>Compact</option><option>Normal</option><option>Relaxed</option></select></label> <label>Chat font size <select></select></label> <label>Timestamps <select><option>Minutes</option><option>Seconds</option><option>Off</option></select></label> <label>Show joins, parts and quits<input type="checkbox"/></label> <label>Show typing indicators<input type="checkbox"/></label> <label>Restore buffer and position<input type="checkbox"/></label> <label>Offer image previews<input type="checkbox"/></label> <!> <!> <p>Alt + ← / → switches buffers. Add Shift to visit unread buffers. Ctrl or ⌘ + K opens search.</p> <div class="choices"><button>Reset display</button> <button class="accept">Done</button></div></dialog>');
function Ju(e, t) {
  Ir(t, !0);
  let n = ni(t, "prefs", 15), i;
  function a() {
    i.showModal();
  }
  var s = { open: a }, o = Wu(), f = q(o), v = m(q(f)), _ = m(f, 2), c = m(q(_));
  vn(c);
  var d = m(_, 2), w = m(q(d));
  it(w, 20, () => [12, 13, 14, 15, 16, 17, 18, 19, 20], Nt, (Q, te) => {
    var E = Uu(), Ge = O(E), me = {};
    D(() => {
      B(Ge, `${te ?? ""} px`), me !== (me = te) && (E.value = (E.__value = me) ?? "");
    }), b(Q, E);
  }), vn(w);
  var y = m(d, 2), k = m(q(y));
  vn(k);
  var M = m(y, 2), g = m(q(M)), T = m(M, 2), C = m(q(T)), N = m(T, 2), Y = m(q(N)), X = m(N, 2), ge = m(q(X)), A = m(X, 2);
  {
    var Z = (Q) => {
      var te = Ku();
      b(Q, te);
    };
    L(A, (Q) => {
      n().previews && Q(Z);
    });
  }
  var $ = m(A, 2);
  {
    var de = (Q) => {
      var te = Gu(), E = xe(te), Ge = m(q(E)), me = m(E, 2);
      {
        var tr = (st) => {
          var rr = Fu();
          b(st, rr);
        };
        L(me, (st) => {
          Notification.permission === "denied" && st(tr);
        });
      }
      D(() => Iu(Ge, t.notify)), P("change", Ge, (st) => {
        st.currentTarget.checked = t.notify, t.toggle();
      }), b(Q, te);
    };
    L($, (Q) => {
      t.supported && Q(de);
    });
  }
  var ke = m($, 4), V = q(ke), Ce = m(V, 2);
  return Et(o, (Q) => i = Q, () => i), P("click", v, () => i.close()), Wn(c, () => n().density, (Q) => n(n().density = Q, !0)), Wn(w, () => n().font, (Q) => n(n().font = Q, !0)), Wn(k, () => n().timestamps, (Q) => n(n().timestamps = Q, !0)), ln(g, () => n().events, (Q) => n(n().events = Q, !0)), ln(C, () => n().typing, (Q) => n(n().typing = Q, !0)), ln(Y, () => n().remember, (Q) => n(n().remember = Q, !0)), ln(ge, () => n().previews, (Q) => n(n().previews = Q, !0)), P("click", V, () => n({ ...la })), P("click", Ce, () => i.close()), b(e, o), Dr(s);
}
Lr(["click", "change"]);
var Vu = /* @__PURE__ */ S('<button title="Drag to resize. Double-click to reset."></button>');
function os(e, t) {
  Ir(t, !0);
  let n = ni(t, "width", 15), i = ni(t, "left", 3, !1), a = 0, s = 0;
  function o(v) {
    n(i() ? dn(v, 156, 360) : dn(v, 106, 310));
  }
  var f = Vu();
  D(() => {
    ft(f, 1, yt({ divider: !0, left: i() })), he(f, "aria-label", i() ? "Resize buffer list" : "Resize member list");
  }), P("pointerdown", f, (v) => {
    v.button === 0 && (v.currentTarget.setPointerCapture(v.pointerId), a = v.clientX, s = n());
  }), P("pointermove", f, (v) => {
    v.currentTarget.hasPointerCapture(v.pointerId) && v.buttons && o(s + (i() ? 1 : -1) * (v.clientX - a));
  }), P("keydown", f, (v) => {
    (v.key === "ArrowLeft" || v.key === "ArrowRight") && (v.preventDefault(), o(n() + (v.key === "ArrowRight" === i() ? 8 : -8)));
  }), P("dblclick", f, () => o(i() ? 184 : 150)), b(e, f), Dr();
}
Lr(["pointerdown", "pointermove", "keydown", "dblclick"]);
function Yu(e) {
  if (/[\p{Cc}\u2028\u2029]/u.test(e)) return { kind: "error", error: "Send one line at a time." };
  const t = e.trimStart();
  if (!t.startsWith("/")) return { kind: "text", body: e };
  const [, n, i = ""] = /^\/(\S*)(?:\s+([\s\S]*))?$/.exec(t), a = n.toLowerCase(), s = i.trim(), o = /^[a-zA-Z_\[\]{}^~|`\\][a-zA-Z0-9_\[\]{}^~|`\\-]{0,63}$/, f = /^[#&][\p{L}\p{M}\p{N}._+~#/|`^!\[\]{}\-]{1,63}$/u;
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
function ls(e, t) {
  const n = e.toLowerCase();
  if (n === t || n.replace(/^[#&@]/, "") === t) return 0;
  let i = 0, a = 0;
  for (const s of t) {
    const o = n.indexOf(s, i);
    if (o < 0) return 1 / 0;
    a += o - i, i = o + s.length;
  }
  return 1 + a;
}
function Xu(e, t) {
  const n = t.trim().toLowerCase().split(/\s+/).filter(Boolean);
  return n.length ? e.map((i) => ({
    item: i,
    rank: n.reduce((a, s) => a + Math.min(ls(i.label, s), ls(i.server, s) + 5), 0)
  })).filter((i) => Number.isFinite(i.rank)).sort((i, a) => i.rank - a.rank).map((i) => i.item) : e;
}
var Zu = /* @__PURE__ */ S("<b> </b>"), Qu = /* @__PURE__ */ S('<button role="option" tabindex="-1"><span> </span> <!> <small class="push"> </small></button>'), $u = /* @__PURE__ */ S("<p>No matching buffers</p>"), ec = /* @__PURE__ */ S('<dialog aria-label="Switch buffer" class="switcher"><header>Switch buffer<button class="push" aria-label="Close switcher">×</button></header> <input role="combobox" aria-label="Find buffer" placeholder="Channel, nickname or network" aria-expanded="true" aria-controls="destinations" autocomplete="off"/> <div id="destinations" role="listbox" aria-label="Buffers"></div></dialog>');
function tc(e, t) {
  Ir(t, !0);
  let n, i, a = /* @__PURE__ */ H(""), s = /* @__PURE__ */ H(0), o = /* @__PURE__ */ fe(() => Xu(t.items, r(a))), f = /* @__PURE__ */ fe(() => Math.min(r(s), r(o).length - 1));
  async function v() {
    p(a, ""), p(s, Math.max(0, t.items.findIndex((C) => C.buffer === t.current)), !0), n.showModal(), await kt(), i.focus(), _();
  }
  function _() {
    n.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" });
  }
  function c(C) {
    C && (n.close(), t.select(C));
  }
  async function d(C) {
    C.isComposing || (C.key === "Enter" ? (C.preventDefault(), c(r(o)[r(f)])) : r(o).length && ["ArrowDown", "ArrowUp"].includes(C.key) && (C.preventDefault(), p(s, (r(f) + (C.key === "ArrowDown" ? 1 : -1) + r(o).length) % r(o).length), await kt(), _()));
  }
  var w = { open: v }, y = ec(), k = q(y), M = m(q(k)), g = m(k, 2);
  Et(g, (C) => i = C, () => i);
  var T = m(g, 2);
  return it(
    T,
    23,
    () => r(o),
    (C) => C.buffer,
    (C, N, Y) => {
      var X = Qu(), ge = q(X), A = O(ge, !0), Z = m(ge, 2);
      {
        var $ = (V) => {
          var Ce = Zu(), Q = O(Ce);
          D(() => B(Q, `${r(N).unread ?? ""}${r(N).highlights ? "!" : ""}`)), b(V, Ce);
        };
        L(Z, (V) => {
          r(N).unread && V($);
        });
      }
      var de = m(Z, 2), ke = O(de, !0);
      D(() => {
        he(X, "id", "dest-" + r(Y)), he(X, "aria-selected", r(Y) === r(f)), B(A, r(N).label), B(ke, r(N).server);
      }), P("click", X, () => c(r(N))), b(C, X);
    },
    (C) => {
      var N = $u();
      b(C, N);
    }
  ), Et(y, (C) => n = C, () => n), D(() => he(g, "aria-activedescendant", r(f) >= 0 ? "dest-" + r(f) : void 0)), P("click", M, () => n.close()), P("input", g, async () => {
    p(s, 0), await kt(), _();
  }), P("keydown", g, d), yn(g, () => r(a), (C) => p(a, C)), b(e, y), Dr(w);
}
Lr(["click", "input", "keydown"]);
const rc = new TextEncoder(), Vr = (e) => rc.encode(e).length, nc = (e) => 157 - Vr("PRIVMSG " + e + " :"), kn = (e) => e.trimStart().startsWith("/") ? "> " + e : e, ic = 1200;
function ac(e, t, n) {
  return /[\p{Cc}\u2028\u2029]/u.test(e) || kn(e) !== e || kn(t) !== t || Vr(t) > ic;
}
function sc(e, t) {
  if (Vr(e) > 1 << 20) return { error: "Paste exceeds 1 MiB. Share a file instead." };
  if (!e.trim()) return { error: "Enter some text." };
  const i = e.replace(/\r\n?|\u2028|\u2029/g, `
`).replaceAll("	", " ");
  if (new RegExp("\\p{Cc}", "u").test(i.replaceAll(`
`, ""))) return { error: "Remove control characters before sharing." };
  const a = kn(i.trim().replace(/\s+/g, " ")), s = nc(t), o = [], f = { draft: a, warning: "Too long to send as individual messages. Share a link instead." };
  if (s < 6) return f;
  for (let v of i.split(`
`))
    for (v = v.trimEnd(); v; ) {
      let _ = 0, c = 0;
      for (const w of v) {
        if (c += Vr(w), c > s - 2) break;
        _ += w.length;
      }
      const d = v.slice(0, _);
      if (d.trim() && o.push(kn(d)), o.length > 200) return f;
      v = v.slice(_);
    }
  return { draft: a, lines: o };
}
const fs = {
  Jirafeau: { hour: "1 hour", day: "1 day", week: "1 week", month: "1 month" },
  Litterbox: { "1h": "1 hour", "12h": "12 hours", "24h": "1 day", "72h": "3 days" },
  PrivateBin: { "5min": "5 minutes", "10min": "10 minutes", "1hour": "1 hour", "1day": "1 day", "1week": "1 week", "1month": "1 month" }
};
var us = /* @__PURE__ */ S('<p role="alert"> </p>'), cs = /* @__PURE__ */ S("<p> </p>"), oc = /* @__PURE__ */ S('<pre class="svelte-18ln2ij"> </pre>'), lc = /* @__PURE__ */ S('<p> </p> <!> <details class="svelte-18ln2ij"><summary class="svelte-18ln2ij">Preview outgoing messages</summary> <!></details>', 1), fc = /* @__PURE__ */ S("<button> </button>"), uc = /* @__PURE__ */ S('<div class="actions svelte-18ln2ij"><!> <button>Insert as one line</button> <button>Share as link…</button></div>'), cc = /* @__PURE__ */ S('<textarea aria-label="Paste text" spellcheck="false" class="svelte-18ln2ij"></textarea> <!> <!>', 1), vs = /* @__PURE__ */ S("<option> </option>"), vc = /* @__PURE__ */ S('<label><input type="checkbox" class="svelte-18ln2ij"/> Burn after reading</label>'), dc = /* @__PURE__ */ S('<label>Upload password (optional)<input type="password" autocomplete="off" class="svelte-18ln2ij"/></label>'), hc = /* @__PURE__ */ S("<button>Back</button>"), _c = /* @__PURE__ */ S('<div class="actions svelte-18ln2ij"><!> <button>Upload</button></div>'), pc = /* @__PURE__ */ S('<strong> </strong> <fieldset class="svelte-18ln2ij"><label>Service <select class="svelte-18ln2ij"></select></label> <label>Expires in <select class="svelte-18ln2ij"></select></label> <!></fieldset> <p> <strong> </strong>. Anyone with the link can read it.</p> <p>Uploading won’t post anything to chat.</p> <!>', 1), gc = /* @__PURE__ */ S('<input aria-label="Share link" readonly="" class="svelte-18ln2ij"/> <div class="actions svelte-18ln2ij"><button> </button> <button>Insert link</button> <button>Post link</button></div>', 1), mc = /* @__PURE__ */ S('<p role="alert">Conversation changed or offline.</p>'), bc = /* @__PURE__ */ S('<p role="status"> </p>'), wc = /* @__PURE__ */ S('<dialog aria-labelledby="share-title" class="svelte-18ln2ij"><h2 id="share-title"> </h2> <p> </p> <!> <!> <!> <!> <button class="push"> </button></dialog>');
function yc(e, t) {
  Ir(t, !0);
  let n, i = /* @__PURE__ */ H(""), a = /* @__PURE__ */ fe(() => sc(r(i), t.target)), s = /* @__PURE__ */ H("Jirafeau"), o = /* @__PURE__ */ H("day"), f = /* @__PURE__ */ H(""), v = /* @__PURE__ */ H(!1), _ = /* @__PURE__ */ H(Ct({})), c = /* @__PURE__ */ H(!1), d = /* @__PURE__ */ H("review"), w = /* @__PURE__ */ H(""), y = /* @__PURE__ */ H(!1), k = /* @__PURE__ */ H(""), M = /* @__PURE__ */ H(""), g = /* @__PURE__ */ H(!1), T = /* @__PURE__ */ H(!1);
  const C = new AbortController();
  function N(F) {
    p(s, F, !0), p(o, F === "Jirafeau" ? "day" : F === "Litterbox" ? "24h" : "1day", !0), p(f, ""), p(v, !1);
  }
  Ki(() => (p(i, t.initial, !0), t.file && p(d, "upload"), n.showModal(), fetch("api/v1/sharing", { signal: C.signal }).then(async (F) => {
    if (F.status === 401) return t.expired();
    if (!F.ok) throw Error();
    const oe = await F.json();
    p(_, oe.Hosts, !0), N(oe.Default), p(c, !0);
  }).catch(() => p(k, "Upload settings unavailable.")), () => {
    p(g, !0), C.abort(), n.close();
  }));
  function Y() {
    if (!r(M)) return t.close();
    p(g, !0), C.abort();
  }
  function X(F) {
    t.insert(F) ? t.close() : p(k, "The combined draft exceeds 4096 bytes. Shorten it or copy the link.");
  }
  async function ge(F) {
    if (r(M) || !t.valid || r(T)) return;
    p(k, "");
    let oe = 0;
    try {
      for (const be of F) {
        if (oe && !r(g) && (p(M, oe + " of " + F.length + " sent"), await new Promise((Ht) => {
          const We = () => {
            clearTimeout(Xe), C.signal.removeEventListener("abort", We), Ht();
          }, Xe = setTimeout(We, 2e3);
          C.signal.addEventListener("abort", We);
        })), r(g) || !t.valid) break;
        p(M, "Sending " + (oe + 1) + " of " + F.length), await t.send(be), oe++;
      }
      if (oe === F.length) return t.close();
      p(k, "Stopped after " + oe + " of " + F.length + " messages.");
    } catch (be) {
      p(k, oe + " sent. " + (be instanceof Error ? be.message : "Check the conversation before retrying."));
    } finally {
      p(T, !0), p(M, "");
    }
  }
  async function A() {
    if (r(M) || !t.valid || !r(_)[r(s)]) return;
    p(k, ""), p(M, "Uploading…");
    const F = r(s) === "PrivateBin", oe = {
      Service: r(s),
      Expiry: r(o),
      Burn: r(v),
      Password: r(f),
      Name: F ? "" : t.file?.name ?? "paste.txt"
    };
    p(f, "");
    try {
      const be = await t.upload(oe, t.file ?? new Blob([r(i)]), C.signal);
      if (be.status === 401) return t.expired();
      if (!be.ok) {
        p(k, await be.text(), !0);
        return;
      }
      p(w, (await be.json()).URL, !0), p(d, "result");
    } catch {
      p(k, "Upload interrupted. The service may have received it.");
    } finally {
      p(M, "");
    }
  }
  async function Z() {
    try {
      await navigator.clipboard.writeText(r(w)), p(y, !0);
    } catch {
      p(k, "Select the link and copy it manually.");
    }
  }
  var $ = wc(), de = q($), ke = O(de, !0), V = m(de, 2), Ce = O(V, !0), Q = m(V, 2);
  {
    var te = (F) => {
      var oe = cc(), be = xe(oe), Ht = m(be, 2);
      {
        var We = (Me) => {
          var Je = us(), _t = O(Je, !0);
          D(() => B(_t, r(a).error)), b(Me, Je);
        }, Xe = (Me) => {
          var Je = cs(), _t = O(Je, !0);
          D(() => B(_t, r(a).warning)), b(Me, Je);
        }, dt = (Me) => {
          var Je = lc(), _t = xe(Je), wt = O(_t), pt = m(_t, 2);
          {
            var ne = (Le) => {
              var Be = cs(), re = O(Be);
              D(() => B(re, `Messages go out two seconds apart. ${r(a).lines.length > 7 ? "Consider a PrivateBin link for long pastes." : ""}`)), b(Le, Be);
            };
            L(pt, (Le) => {
              r(a).lines.length > 1 && Le(ne);
            });
          }
          var Se = m(pt, 2), Ue = m(q(Se), 2);
          it(Ue, 17, () => r(a).lines, Nt, (Le, Be) => {
            var re = oc(), Te = O(re, !0);
            D(() => B(Te, r(Be))), b(Le, re);
          }), D(() => B(wt, `${r(a).lines.length ?? ""} message${r(a).lines.length === 1 ? "" : "s"} · Blank lines skipped · Slash commands quoted with >`)), b(Me, Je);
        };
        L(Ht, (Me) => {
          r(a).error ? Me(We) : r(a).warning ? Me(Xe, 1) : r(a).lines && Me(dt, 2);
        });
      }
      var ht = m(Ht, 2);
      {
        var ir = (Me) => {
          var Je = uc(), _t = q(Je);
          {
            var wt = (Se) => {
              var Ue = fc(), Le = O(Ue);
              D(() => B(Le, `Send ${r(a).lines.length === 1 ? "message" : r(a).lines.length + " messages"}`)), P("click", Ue, () => ge(r(a).lines)), b(Se, Ue);
            };
            L(_t, (Se) => {
              r(a).lines && Se(wt);
            });
          }
          var pt = m(_t, 2), ne = m(pt, 2);
          D(() => ne.disabled = !r(c)), P("click", pt, () => X(r(a).draft)), P("click", ne, () => {
            r(_).PrivateBin && N("PrivateBin"), p(d, "upload"), p(k, "");
          }), b(Me, Je);
        };
        L(ht, (Me) => {
          !r(M) && !r(T) && !r(a).error && t.valid && Me(ir);
        });
      }
      D(() => be.readOnly = !!r(M) || r(T)), yn(be, () => r(i), (Me) => p(i, Me)), b(F, oe);
    }, E = (F) => {
      var oe = pc(), be = xe(oe), Ht = O(be), We = m(be, 2), Xe = q(We), dt = m(q(Xe));
      it(dt, 21, () => Object.keys(fs), Nt, (re, Te) => {
        var Pe = er(), gt = xe(Pe);
        {
          var ar = (Re) => {
            var we = vs(), sr = O(we, !0), ot = {};
            D(() => {
              B(sr, r(Te)), ot !== (ot = r(Te)) && (we.value = (we.__value = ot) ?? "");
            }), b(Re, we);
          };
          L(gt, (Re) => {
            (!t.file || r(Te) !== "PrivateBin") && Re(ar);
          });
        }
        b(re, Pe);
      });
      var ht;
      vn(dt);
      var ir = m(Xe, 2), Me = m(q(ir));
      it(Me, 21, () => Object.entries(fs[r(s)]), Nt, (re, Te) => {
        let Pe = /* @__PURE__ */ Vi(() => Tl(r(Te), 2)), gt = () => r(Pe)[0], ar = () => r(Pe)[1];
        var Re = vs(), we = O(Re, !0), sr = {};
        D(() => {
          B(we, ar()), sr !== (sr = gt()) && (Re.value = (Re.__value = sr) ?? "");
        }), b(re, Re);
      }), vn(Me);
      var Je = m(ir, 2);
      {
        var _t = (re) => {
          var Te = vc(), Pe = q(Te);
          ln(Pe, () => r(v), (gt) => p(v, gt)), b(re, Te);
        }, wt = (re) => {
          var Te = dc(), Pe = m(q(Te));
          yn(Pe, () => r(f), (gt) => p(f, gt)), b(re, Te);
        };
        L(Je, (re) => {
          r(s) === "PrivateBin" ? re(_t) : r(s) === "Jirafeau" && re(wt, 1);
        });
      }
      var pt = m(We, 2), ne = q(pt), Se = m(ne), Ue = O(Se, !0), Le = m(pt, 4);
      {
        var Be = (re) => {
          var Te = _c(), Pe = q(Te);
          {
            var gt = (Re) => {
              var we = hc();
              P("click", we, () => {
                p(d, "review"), p(f, ""), p(k, "");
              }), b(Re, we);
            };
            L(Pe, (Re) => {
              !t.file && !r(g) && Re(gt);
            });
          }
          var ar = m(Pe, 2);
          D(() => ar.disabled = !t.valid || !r(_)[r(s)] || r(g)), P("click", ar, A), b(re, Te);
        };
        L(Le, (re) => {
          r(M) || re(Be);
        });
      }
      D(
        (re) => {
          B(Ht, `${t.file?.name ?? (r(s) === "PrivateBin" ? "Encrypted paste" : "paste.txt") ?? ""} · ${re ?? ""} bytes`), We.disabled = !!r(M) || !r(c), ht !== (ht = r(s)) && (dt.value = (dt.__value = ht) ?? "", sa(dt, ht)), B(ne, `${r(s) === "PrivateBin" ? "Irkki encrypts the text on the terminal host before sending it to" : "The file is shared without encryption at"} `), B(Ue, r(_)[r(s)] ?? "unavailable service");
        },
        [
          () => (t.file ?? new Blob([r(i)])).size.toLocaleString()
        ]
      ), P("change", dt, (re) => N(re.currentTarget.value)), Wn(Me, () => r(o), (re) => p(o, Me.multiple ? Jf(r(o), re) : re)), b(F, oe);
    }, Ge = (F) => {
      var oe = gc(), be = xe(oe), Ht = m(be, 2), We = q(Ht), Xe = O(We, !0), dt = m(We, 2), ht = m(dt, 2);
      D(() => {
        No(be, r(w)), B(Xe, r(y) ? "Copied" : "Copy link"), dt.disabled = !t.valid || !!r(M), ht.disabled = !t.valid || !!r(M) || r(T);
      }), P("click", be, (ir) => ir.currentTarget.select()), P("click", We, Z), P("click", dt, () => X(r(w))), P("click", ht, () => ge([r(w)])), b(F, oe);
    };
    L(Q, (F) => {
      r(d) === "review" ? F(te) : r(d) === "upload" ? F(E, 1) : F(Ge, -1);
    });
  }
  var me = m(Q, 2);
  {
    var tr = (F) => {
      var oe = mc();
      b(F, oe);
    };
    L(me, (F) => {
      t.valid || F(tr);
    });
  }
  var st = m(me, 2);
  {
    var rr = (F) => {
      var oe = us(), be = O(oe, !0);
      D(() => B(be, r(k))), b(F, oe);
    };
    L(st, (F) => {
      r(k) && F(rr);
    });
  }
  var nr = m(st, 2);
  {
    var Br = (F) => {
      var oe = bc(), be = O(oe, !0);
      D(() => B(be, r(g) ? "Stopping…" : r(M))), b(F, oe);
    };
    L(nr, (F) => {
      r(M) && F(Br);
    });
  }
  var Nn = m(nr, 2), Zr = O(Nn, !0);
  Et($, (F) => n = F, () => n), D(() => {
    B(ke, r(d) === "review" ? "Review paste" : r(d) === "upload" ? "Share with a link" : "Link ready"), B(Ce, t.label), B(Zr, r(M) ? "Stop" : r(d) === "result" || r(T) ? "Close" : "Cancel");
  }), Oe("cancel", $, (F) => {
    F.preventDefault(), Y();
  }), P("click", Nn, Y), b(e, $), Dr();
}
Lr(["click", "change"]);
function kc(e, t) {
  e.sent.at(-1)?.text !== t.text && (e.sent.push({ text: t.text }), e.sent.length > 50 && e.sent.shift());
  const i = e.pending;
  return Eo(e), i;
}
function Eo(e) {
  e.index = e.sent.length, e.pending = void 0;
}
function xc(e, t, n) {
  if (n === -1 && e.index > 0)
    return e.pending ??= { text: t.text }, e.index--, e.sent[e.index];
  if (!e.pending || n === -1) return;
  if (n === 1 && ++e.index < e.sent.length) return e.sent[e.index];
  const i = e.pending;
  return Eo(e), i;
}
function ds(e, t, n, i) {
  const a = e.slice(0, t).match(/\S+$/u)?.[0];
  if (!a) return;
  const s = a.startsWith("@");
  if (!s && !i) return;
  const o = a.slice(s ? 1 : 0).toLowerCase(), f = e.slice(0, t - a.length), v = e.slice(t).replace(/^\S+/u, ""), _ = (!f && !s ? ":" : "") + (v ? "" : " "), c = /* @__PURE__ */ new Set(), d = [];
  for (const { Nick: w } of n) {
    const y = w.toLowerCase();
    !y.startsWith(o) || c.has(y) || !w || /[\s\p{Cc}]/u.test(w) || f.length + Number(s) + w.length + _.length + v.length > 4096 || (c.add(y), d.push(w));
  }
  if (d.length)
    return d.sort((w, y) => w.localeCompare(y, void 0, { sensitivity: "base" })), { text: e, caret: t, names: d, before: f + (s ? "@" : ""), suffix: _, after: v };
}
function Sc(e, t) {
  const n = e.before + e.names[t] + e.suffix;
  return { text: n + e.after, caret: n.length };
}
var Tc = /* @__PURE__ */ S('<button type="button" tabindex="-1"> </button>'), Nc = /* @__PURE__ */ S('<div class="suggestions" role="group" aria-label="Nickname suggestions"></div>'), Ec = /* @__PURE__ */ S('<div class="suggestions history" role="group" aria-label="Sent messages"><button type="button" aria-label="Older sent message">↑</button> <small> </small> <button type="button" aria-label="Newer sent message">↓</button> <button type="button" class="push">Restore draft</button></div>'), Cc = /* @__PURE__ */ S('<button type="button" aria-label="Sent messages" title="Recall sent messages"><svg viewBox="0 0 24 24"><path d="M3 4v6h6M3 10a9 9 0 1 1 2 8M12 7v5l3 2"></path></svg></button>'), Mc = /* @__PURE__ */ S('<label class="prompt" for="message"><bdi> </bdi> &gt;</label> <input id="message" aria-label="Message" autocomplete="off" maxlength="4096" title="Tab completes a nickname. Up and Down browse sent messages. Escape restores your draft."/> <!>', 1);
function Ac(e, t) {
  Ir(t, !0);
  let n = ni(t, "draft", 15), i, a = /* @__PURE__ */ H(void 0), s = /* @__PURE__ */ H(-1), o = /* @__PURE__ */ fe(() => Math.max(0, r(s) - 2)), f = !1;
  function v() {
    p(a, void 0), p(s, -1);
  }
  function _() {
    n(n().error = "", !0), n(n().confirm = 0, !0), n(n().uncertain = !1, !0);
  }
  function c(A) {
    _(), f = !1, n(n().text = i.value, !0), v(), A.isComposing || p(a, ds(i.value, i.selectionStart, t.members, !1));
  }
  async function d(A, Z = A.length) {
    n(n().text = A, !0), await kt(), i?.isConnected && i.value === A && i.setSelectionRange(Z, Z);
  }
  function w(A, Z = !1) {
    if (!r(a) || t.sending) return;
    const $ = Sc(r(a), A);
    _(), p(s, A, !0), d($.text, $.caret), (Z || r(a).names.length === 1) && v(), i.focus();
  }
  function y(A) {
    if (t.sending || A.isComposing || A.ctrlKey || A.metaKey || A.altKey) return;
    const Z = A.key;
    if (Z === "Escape" && r(a)) {
      A.preventDefault(), A.stopPropagation(), r(s) >= 0 && d(r(a).text, r(a).caret), v(), f = !0;
      return;
    }
    if (Z === "Tab" && !f && i.selectionStart === i.selectionEnd && !n().uncertain && !n().confirm) {
      if (p(a, r(a) ?? ds(i.value, i.selectionStart, t.members, !0)), !r(a)) return;
      A.preventDefault();
      const $ = r(a).names.length;
      w(A.shiftKey ? r(s) <= 0 ? $ - 1 : r(s) - 1 : (r(s) + 1) % $);
      return;
    }
    Z !== "Shift" && (v(), f = !1, !(A.shiftKey || n().uncertain || n().confirm || i.selectionStart !== i.selectionEnd) && (Z !== "ArrowUp" && Z !== "ArrowDown" && Z !== "Escape" || k(Z === "Escape" ? "restore" : Z === "ArrowUp" ? -1 : 1) && (A.preventDefault(), A.stopPropagation())));
  }
  function k(A) {
    if (t.sending || n().uncertain || n().confirm) return !1;
    const Z = xc(n().history, n(), A);
    return Z ? (v(), n(n().error = "", !0), d(Z.text), i.focus(), !0) : !1;
  }
  var M = Mc(), g = xe(M), T = q(g), C = O(T, !0), N = m(g, 2);
  Et(N, (A) => i = A, () => i);
  var Y = m(N, 2);
  {
    var X = (A) => {
      var Z = Nc();
      it(Z, 21, () => r(a).names.slice(r(o), r(o) + 6), Nt, ($, de, ke, V) => {
        var Ce = Tc(), Q = O(Ce, !0);
        D(() => {
          he(Ce, "aria-pressed", r(s) === ke + r(o)), B(Q, r(de));
        }), P("pointerdown", Ce, (te) => te.preventDefault()), P("click", Ce, () => w(ke + r(o), !0)), b($, Ce);
      }), b(A, Z);
    }, ge = (A) => {
      var Z = er(), $ = xe(Z);
      {
        var de = (V) => {
          var Ce = Ec(), Q = q(Ce), te = m(Q, 2), E = O(te), Ge = m(te, 2), me = m(Ge, 2);
          D(() => {
            Q.disabled = t.sending || !n().history.index, B(E, `${n().history.index + 1} / ${n().history.sent.length ?? ""}`), Ge.disabled = t.sending, me.disabled = t.sending;
          }), P("click", Q, () => k(-1)), P("click", Ge, () => k(1)), P("click", me, () => k("restore")), b(V, Ce);
        }, ke = (V) => {
          var Ce = Cc();
          D(() => Ce.disabled = t.sending), P("click", Ce, () => k(-1)), b(V, Ce);
        };
        L($, (V) => {
          n().history.pending ? V(de) : V(ke, -1);
        });
      }
      b(A, Z);
    };
    L(Y, (A) => {
      r(a) && !t.sending ? A(X) : n().history.sent.length && !n().uncertain && !n().confirm && A(ge, 1);
    });
  }
  D(() => {
    he(g, "title", t.nick), B(C, t.nick), No(N, n().text), N.readOnly = t.sending, he(N, "placeholder", "Message " + t.name);
  }), P("keydown", N, y), P("input", N, c), P("click", N, v), Oe("blur", N, v), Oe("paste", N, (A) => {
    (!A.clipboardData || t.transfer(A.clipboardData, i, !1)) && A.preventDefault();
  }), Oe("dragover", N, (A) => A.preventDefault()), Oe("drop", N, (A) => {
    A.preventDefault(), A.dataTransfer && t.transfer(A.dataTransfer, i, !0);
  }), b(e, M), Dr();
}
Lr(["keydown", "input", "click", "pointerdown"]);
var Ic = /* @__PURE__ */ S("<small>Image unavailable</small>"), Dc = /* @__PURE__ */ S('<img class="inline-image" alt="Linked preview" referrerpolicy="no-referrer" decoding="async"/>'), Lc = /* @__PURE__ */ S('<button class="preview"> </button> <!>', 1);
function Bc(e, t) {
  let n = /* @__PURE__ */ H(!1), i = /* @__PURE__ */ H(!1);
  var a = Lc(), s = xe(a), o = O(s, !0), f = m(s, 2);
  {
    var v = (_) => {
      var c = er(), d = xe(c);
      {
        var w = (k) => {
          var M = Ic();
          b(k, M);
        }, y = (k) => {
          var M = Dc();
          D(() => he(M, "src", t.href)), Oe("error", M, () => p(i, !0)), b(k, M);
        };
        L(d, (k) => {
          r(i) ? k(w) : k(y, -1);
        });
      }
      b(_, c);
    };
    L(f, (_) => {
      r(n) && _(v);
    });
  }
  D(() => {
    he(s, "aria-expanded", r(n)), B(o, r(n) ? "Hide image" : "Preview");
  }), P("click", s, () => {
    p(i, !1), p(n, !r(n));
  }), b(e, a);
}
Lr(["click"]);
function hs(e, t) {
  const n = t ?? [{ Text: e }];
  if (!/https?:\/\//i.test(e)) return n;
  const i = [];
  let a = 0, s = 0, o = 0;
  function f(v, _) {
    for (; a < v && s < n.length; ) {
      const c = n[s], d = o + c.Text.length;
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
    const w = v.index + v[0].length - _.length;
    f(w, !0), i.push({ Text: c, href: d.href }), f(w + c.length, !1);
  }
  return f(e.length, !0), i;
}
function Pc(e) {
  try {
    const t = new URL(e);
    return t.protocol === "https:" && !t.username && !t.password && /\.(avif|gif|jpe?g|png|webp)$/i.test(t.pathname);
  } catch {
    return !1;
  }
}
function fa(e) {
  return e.Nick ? e.Text.slice(e.Nick.length + 3) : e.Text;
}
const Rc = new Intl.DateTimeFormat([], { dateStyle: "medium" });
function Oc(e, t) {
  const n = [], i = e.map((s) => {
    const o = new Date(s.At), f = fa(s), v = /[\u2500-\u259f]/u.test(f), _ = !/https?:\/\//i.test(f) && (/^[\s|_\\/=~+.*:#-]{3,}$/.test(f) || (f.match(/[|_\\/]/g)?.length ?? 0) >= 3), c = s.Runs?.some((w) => w.BG), d = !!s.Art || v || _ || !f.trim() || c && / {2}/.test(f) || / {4}/.test(f);
    return { time: o, date: Rc.format(o), candidate: d, art: !!s.Art };
  }), a = (s, o) => !t && !e[s].Source && !!e[o] && !e[s].Mode && !e[o].Mode && e[s].Nick === e[o].Nick && i[s].date === i[o].date;
  for (let s = 0; s < e.length; s++) {
    const o = e[s], { time: f, date: v, candidate: _ } = i[s], c = a(s, s - 1), d = a(s, s + 1), w = i[s].art || _ && (c && i[s - 1].candidate || d && i[s + 1].candidate) || c && d && i[s - 1].art && i[s + 1].art, y = n.at(-1);
    w && c && y?.art ? (y.rows.push(o), y.highlight ||= o.Highlight) : n.push({ time: f, date: v, first: o, rows: [o], art: w, highlight: o.Highlight });
  }
  return n;
}
function Hc(e) {
  const t = e.charCodeAt(0), n = "var(--ink-cell)", i = (a, s) => "linear-gradient(to " + a + ", " + n + " " + s * 12.5 + "%, transparent 0)";
  if (e === "▀") return i("bottom", 4);
  if (t >= 9601 && t <= 9608) return i("top", t - 9600);
  if (t >= 9609 && t <= 9615) return i("right", 9616 - t);
  if (e === "▐") return i("left", 4);
  if (e === "▔") return i("bottom", 1);
  if (e === "▕") return i("left", 1);
  if (t >= 9617 && t <= 9619) {
    const a = "color-mix(in srgb, " + n + " " + (t - 9616) * 25 + "%, transparent)";
    return "linear-gradient(" + a + "," + a + ")";
  }
  if (t >= 9622 && t <= 9631) {
    const a = [4, 8, 1, 13, 9, 7, 11, 2, 6, 14][t - 9622];
    return [1, 2, 4, 8].flatMap((s, o) => a & s ? ["linear-gradient(" + n + "," + n + ") " + (o % 2 ? "right" : "left") + " " + (o < 2 ? "top" : "bottom") + " / 50% 50% no-repeat"] : []).join(",");
  }
}
function qc(e) {
  const t = [];
  for (const n of e.Runs ?? [{ Text: fa(e) }]) {
    const i = n.Text.replace(/[\u200b\ufeff]/g, "").replaceAll("	", "    ");
    for (const [a] of i.matchAll(/([▀-█░-▓])\1*|[▉-▐▔-▟]|[^▀-▟]+/gu)) {
      const s = Hc(a[0]), o = n.ArtBG ?? n.BG ?? "transparent";
      t.push({
        run: n,
        text: a,
        width: Array.from(a).length,
        painted: !!s,
        background: s ? s + " " + o : o
      });
    }
  }
  return t;
}
var jc = /* @__PURE__ */ S('<button class="veil" aria-label="Close panel"></button>'), _s = /* @__PURE__ */ S("<b> </b>"), zc = /* @__PURE__ */ S('<b class="count hot"> </b>'), Uc = /* @__PURE__ */ S("<small>offline</small>"), Kc = /* @__PURE__ */ S('<button class="add" title="Join channel">+</button>'), Fc = /* @__PURE__ */ S('<button class="network server"><span class="label"> </span> <!></button>'), Gc = /* @__PURE__ */ S('<button><span class="label"> </span> <!></button>'), Wc = /* @__PURE__ */ S("<!> <!>", 1), Jc = /* @__PURE__ */ S('<small class="empty"> </small>'), Vc = /* @__PURE__ */ S('<div class="network-row"><button class="network"><span class="label"> </span> <!> <!></button> <!></div> <!>', 1), Yc = /* @__PURE__ */ S('<button class="bell" aria-label="Desktop notifications"><svg viewBox="0 0 24 24"><path d="M5 10a7 7 0 0 1 14 0v4l2 3H3l2-3zM10 21h4"></path></svg></button>'), Xc = /* @__PURE__ */ S('<button id="topic" aria-label="Channel topic"><span> </span></button>'), Zc = /* @__PURE__ */ S('<button title="Members" aria-label="Members"><svg viewBox="0 0 24 24"><path d="M15 20v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M12 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0M16 4q6 3 0 6M18 14q4 1 4 6"></path></svg></button>'), Qc = /* @__PURE__ */ S('<button title="Join channel" aria-label="Join channel">+</button>'), $c = /* @__PURE__ */ S('<!> <button title="Leave channel" aria-label="Leave channel"><svg viewBox="0 0 24 24"><path d="M5 5l14 14M19 5L5 19"></path></svg></button>', 1), ev = /* @__PURE__ */ S('<a target="_blank" rel="noopener noreferrer"> </a>'), tv = /* @__PURE__ */ S('<div class="expanded-topic body"></div>'), rv = /* @__PURE__ */ S('<div class="note" role="status"> <button aria-label="Dismiss">×</button></div>'), nv = /* @__PURE__ */ S('<div id="search"><input type="search" placeholder="Search recent messages" aria-label="Search recent messages"/> <small> </small><button>Close</button></div>'), iv = /* @__PURE__ */ S('<button class="older"> </button>'), av = /* @__PURE__ */ S('<div class="date"> </div>'), sv = /* @__PURE__ */ S('<div id="unread" role="separator" aria-label="Unread messages">New messages</div>'), ov = /* @__PURE__ */ S("<time> </time>"), lv = /* @__PURE__ */ S('<button aria-haspopup="dialog"> </button>'), fv = /* @__PURE__ */ S('<b class="nick"> </b>'), uv = /* @__PURE__ */ S('<button class="source"> </button>'), ps = /* @__PURE__ */ S("<span> </span>"), cv = /* @__PURE__ */ S('<div class="row"></div>'), vv = /* @__PURE__ */ S('<div class="body art"></div>'), dv = /* @__PURE__ */ S('<a target="_blank" rel="noopener noreferrer"> </a><!>', 1), hv = /* @__PURE__ */ S('<div class="body"></div>'), _v = /* @__PURE__ */ S("<!> <!> <div><!> <!> <!> <!></div>", 1), pv = /* @__PURE__ */ S('<div class="notice"><!></div>'), gv = /* @__PURE__ */ S('<button class="latest">Latest ↓</button>'), mv = /* @__PURE__ */ S('<small class="typing" role="status"> </small>'), bv = /* @__PURE__ */ S('<p class="feedback" role="alert"> </p>'), wv = /* @__PURE__ */ cu('<svg viewBox="0 0 24 24"><path d="M21 3L3 10l8 3 3 8zM11 13L21 3"></path></svg>'), yv = /* @__PURE__ */ S('<!> <form class="composer"><!> <input hidden="" type="file"/> <button type="button" aria-label="Share file" title="Share file"><svg viewBox="0 0 24 24"><path d="M21 11.5l-8.8 8.8a6 6 0 0 1-8.5-8.5l9-9a4 4 0 0 1 5.7 5.7l-9 9a2 2 0 0 1-2.8-2.8L15 6.3"></path></svg></button> <button class="send"><!></button></form>', 1), kv = /* @__PURE__ */ S('<small class="push"> </small>'), xv = /* @__PURE__ */ S("<footer><small> </small> <!></footer>"), Sv = /* @__PURE__ */ S('<button aria-haspopup="dialog"><b> </b><span> </span></button>'), Tv = /* @__PURE__ */ S("<small>No members listed</small>"), Nv = /* @__PURE__ */ S('<aside id="right"><!> <header>Members <small> </small><button class="push" aria-label="Close members">×</button></header> <section id="roster"></section></aside>'), Ev = /* @__PURE__ */ S('<label>Channel name<input required="" maxlength="64" autocomplete="off" placeholder="#channel"/></label>'), Cv = /* @__PURE__ */ S("<p>This also leaves the channel in your terminal.</p>"), Mv = /* @__PURE__ */ S("<p>New messages will be visible in your terminal and all signed-in browsers. Treat this chat as unencrypted.</p>"), gs = /* @__PURE__ */ S('<p role="alert"> </p>'), Av = /* @__PURE__ */ S('<form><h2 id="operation-title"> </h2> <p> </p> <!> <!> <div class="choices"><button type="button">Cancel</button> <button class="accept"> </button></div></form>'), Iv = /* @__PURE__ */ S('<p role="status">Waiting for reply…</p>'), Dv = /* @__PURE__ */ S("<pre> </pre>"), Lv = /* @__PURE__ */ S("<button>Message</button>"), Bv = /* @__PURE__ */ S("<button>Mention</button> <button>WHOIS</button> <!>", 1), ms = /* @__PURE__ */ S("<button> </button>"), Pv = /* @__PURE__ */ S('<div class="actions modes"></div>'), Rv = /* @__PURE__ */ S('<!> <!> <div class="actions"><!> <!></div> <!>', 1), Ov = /* @__PURE__ */ S("<small> </small> <!>", 1), Hv = /* @__PURE__ */ S("<p>Buffer changed. Select the nickname again.</p>"), qv = /* @__PURE__ */ S('<!> <!> <aside id="left"><!> <header id="brand"><svg viewBox="0 0 24 24"><path d="M5 3h14q3 0 3 3v10q0 3-3 3h-9l-6 3v-3q-2 0-2-3V6q0-3 3-3Z M6 8l3 3-3 3m6 0h5"></path></svg> irkki <button class="switch" aria-label="Switch buffer" title="Switch buffer (Ctrl+K)"><svg viewBox="0 0 24 24"><circle cx="10" cy="10" r="7"></circle><path d="M15 15l6 6"></path></svg></button> <small class="push" role="status"><i></i> </small></header> <nav aria-label="Networks"><button><span class="label">@ Highlights</span> <!></button> <!></nav> <footer><div><small>Session</small><code> </code></div> <button class="push" aria-label="Web settings" title="Web settings"><svg viewBox="0 0 24 24"><path d="M3 6h4m4 0h10M3 12h10m4 0h4M3 18h4m4 0h10"></path><circle cx="9" cy="6" r="2"></circle><circle cx="15" cy="12" r="2"></circle><circle cx="9" cy="18" r="2"></circle></svg></button> <!> <form method="post" action="logout"><button title="Sign out" aria-label="Sign out"><svg viewBox="0 0 24 24"><path d="M10 4H4v16h6M9 12h12m-5-5 5 5-5 5"></path></svg></button></form></footer></aside> <main><header><button id="menu" aria-label="Networks"><svg viewBox="0 0 24 24"><path d="M3 5h18M3 12h18M3 19h18"></path></svg></button> <strong> </strong> <!> <button class="push" title="Search messages" aria-label="Search messages"><svg viewBox="0 0 24 24"><path d="M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 0 1 15 0M16 16l5 5"></path></svg></button> <!> <!></header> <!> <!> <!> <section id="log" aria-label="Messages"><!> <!></section> <!> <!> <!></main> <!> <dialog aria-labelledby="operation-title"><!></dialog> <!> <!> <dialog class="person" closedby="any" aria-label="Nickname actions"><header> <button class="push" aria-label="Close nickname actions">×</button></header> <!></dialog>', 1);
function jv(e, t) {
  Ir(t, !0);
  let n = /* @__PURE__ */ H([]), i = /* @__PURE__ */ H(0), a = /* @__PURE__ */ H(0);
  const s = typeof Notification < "u";
  let o = /* @__PURE__ */ H(!1), f;
  function v() {
    f?.close(), f = void 0;
  }
  async function _() {
    if (r(o)) {
      p(o, !1), v();
      return;
    }
    try {
      p(o, await Notification.requestPermission() === "granted"), r(o) || p(Ke, "Notifications are off. Allow notifications in your browser settings to enable them.");
    } catch {
      p(Ke, "This browser cannot show desktop notifications.");
    }
  }
  function c(l) {
    const { total: u, hot: h, alerts: x } = Pu(l.Networks ?? [], r(n));
    if (Ou(l.Theme), Hu(u, h, l.Theme), h || v(), !r(o) || !x.length || document.hasFocus() && !document.hidden) return;
    const I = x[0];
    try {
      v(), f = new Notification(I.private ? "Irkki · Private message" : "Irkki · Highlight", {
        body: x.length > 1 ? "Activity in " + x.length + " buffers" : I.label,
        tag: "irkki-activity"
      }), f.onclick = () => {
        if (X) return;
        window.focus();
        const j = r(nr).find((J) => J.network === I.network && J.buffer === I.buffer);
        j && !document.querySelector("dialog[open]") && Zr(j), v();
      };
    } catch {
      p(o, !1), p(Ke, "Desktop notifications unavailable. Check your browser settings.");
    }
  }
  let d = /* @__PURE__ */ H("Connecting…"), w = /* @__PURE__ */ H(!1), y = /* @__PURE__ */ H(window.innerWidth > 920), k = /* @__PURE__ */ H(!1), M = /* @__PURE__ */ H(""), g, T = /* @__PURE__ */ H(void 0), C = /* @__PURE__ */ H(0), N = !1, Y = !1, X = !1, ge, A, Z, $ = /* @__PURE__ */ H(!0), de = /* @__PURE__ */ H(/* @__PURE__ */ new Set()), ke, V = /* @__PURE__ */ H(Ct(ju()));
  Vs(() => {
    const l = JSON.stringify(r(V));
    kt().then(() => {
      r($) && g && !r(k) && (g.scrollTop = g.scrollHeight);
    });
    try {
      localStorage.setItem("irkki.display", l);
    } catch {
    }
  });
  let Ce = /* @__PURE__ */ fe(() => new Intl.DateTimeFormat([], {
    hour: "2-digit",
    minute: "2-digit",
    second: r(V).timestamps === "Seconds" ? "2-digit" : void 0,
    hourCycle: "h23"
  }));
  function Q(l) {
    let u = 0;
    for (const h of l) u = u * 31 + h.charCodeAt(0) >>> 0;
    return "c" + u % 6;
  }
  let te = /* @__PURE__ */ fe(() => r(n).find((l) => l.ID === r(i))), E = /* @__PURE__ */ fe(() => r(te)?.Buffers?.find((l) => l.ID === r(a))), Ge = /* @__PURE__ */ fe(() => r(E)?.Members ?? []), me = /* @__PURE__ */ H(!1), tr = /* @__PURE__ */ H([]), st = /* @__PURE__ */ H(!1), rr, nr = /* @__PURE__ */ fe(() => r(n).flatMap((l) => (l.Buffers ?? []).map((u) => ({
    network: l.ID,
    buffer: u.ID,
    label: (u.Private ? "@" : "") + (u.Label || u.Name),
    server: l.Name + (u.Server ? " / " + u.Server : ""),
    unread: Me(u),
    highlights: u.Highlights
  })))), Br = /* @__PURE__ */ fe(() => r(nr).reduce((l, u) => l + u.highlights, 0)), Nn = /* @__PURE__ */ fe(() => [
    ...r(nr),
    {
      network: 0,
      buffer: 0,
      label: "@ Highlights",
      server: "All networks",
      unread: r(Br),
      highlights: r(Br)
    }
  ]);
  function Zr(l) {
    const u = r(n).find((h) => h.ID === l.network)?.Buffers?.find((h) => h.ID === l.buffer)?.Group;
    r(de).has(l.network) && ht(l.network), u && r(de).has(u) && ht(u), Or(), Xt(l.network, l.buffer, !0), kt().then(() => document.getElementById("message")?.focus());
  }
  let F = /* @__PURE__ */ H(/* @__PURE__ */ new Set());
  function oe(l) {
    return r(i) + "/" + r(E)?.Group + "/" + l.toLowerCase();
  }
  function be(l) {
    return (r(V).events || !l.Membership) && !r(F).has(oe(l.Nick ?? ""));
  }
  let Ht = /* @__PURE__ */ fe(() => {
    if (!r(me)) return (r(E)?.Lines ?? []).filter(be);
    const l = [];
    for (const { Network: u, Buffer: h, Line: x } of r(tr)) {
      const I = r(n).find((J) => J.ID === u), j = I?.Buffers?.find((J) => J.ID === h);
      !I || !j || r(F).has(u + "/" + j.Group + "/" + (x.Nick ?? "").toLowerCase()) || l.push({
        ...x,
        Source: {
          network: u,
          buffer: h,
          label: I.Name + " / " + j.Name
        }
      });
    }
    return l;
  }), We = /* @__PURE__ */ fe(() => r(Ht).filter((l) => l.Text.toLowerCase().includes(r(M).toLowerCase()))), Xe = /* @__PURE__ */ fe(() => Oc(r(We), !!r(M))), dt = /* @__PURE__ */ fe(() => {
    const l = r(E)?.UnreadDepth ?? 0;
    if (r(k) || !l || !r(E)?.Lines) return -1;
    const u = r(E).Lines.slice(-l).find(be);
    return u ? r(Xe).findIndex((h) => h.rows.includes(u)) : -1;
  });
  function ht(l) {
    r(de).has(l) ? r(de).delete(l) : r(de).add(l), p(de, new Set(r(de)));
  }
  function ir(l) {
    const u = /* @__PURE__ */ new Map();
    for (const h of l.Buffers ?? [])
      u.has(h.Group) || u.set(h.Group, []), u.get(h.Group).push(h);
    return Array.from(u.values());
  }
  function Me(l) {
    return l.Muted ? l.Highlights : l.Unread;
  }
  function Je() {
    const l = g.getBoundingClientRect().top, u = g.getElementsByClassName("msg");
    for (let h = 0; h < u.length; h++) {
      const x = u[h].getBoundingClientRect().top - l;
      if (x >= 0 && x < g.clientHeight && r(Xe)[h])
        return { line: r(Xe)[h].first, offset: x };
    }
  }
  function _t(l) {
    if (!l) return;
    const { line: u, offset: h } = l, x = r(Xe).findIndex((j) => j.first.At === u.At && j.first.Text === u.Text), I = g.getElementsByClassName("msg")[x];
    I && (g.scrollTop += I.getBoundingClientRect().top - g.getBoundingClientRect().top - h);
  }
  let wt, pt = /* @__PURE__ */ H(Ct({})), ne = /* @__PURE__ */ fe(() => r(pt)[r(a)]), Se = /* @__PURE__ */ H(!1), Ue, Le = /* @__PURE__ */ H(0), Be = 0, re = /* @__PURE__ */ H(100), Te = /* @__PURE__ */ H(!1), Pe = /* @__PURE__ */ fe(() => !!r(E)?.Target && r(d) === "Live");
  const gt = "Delivery uncertain. Check the channel before sending again.", ar = {
    op: "Grant operator status to",
    deop: "Remove operator status from",
    voice: "Give voice to",
    devoice: "Remove voice from",
    kick: "Kick"
  };
  let Re, we = /* @__PURE__ */ H(void 0), sr = /* @__PURE__ */ H(""), ot = /* @__PURE__ */ H(""), Ve = /* @__PURE__ */ H(!1), Ke = /* @__PURE__ */ H(""), mr, Ze, Qe = /* @__PURE__ */ H(""), ua = /* @__PURE__ */ H(0), ci = /* @__PURE__ */ H(0), Qr = /* @__PURE__ */ H(Ct([])), vi = /* @__PURE__ */ fe(() => r(a) === r(ua) && r(E)?.Target === r(ci)), Pr = /* @__PURE__ */ fe(() => r(Ge).find((l) => l.Nick === r(Qe))), Co = /* @__PURE__ */ fe(() => r(Pr) && r(Qe) !== r(E)?.OwnNick && r(Ge).some((l) => l.Nick === r(E)?.OwnNick && /[~&@]/.test(l.Prefix)));
  function di(l) {
    return r(te)?.Buffers?.find((u) => u.Private && u.Group === r(E)?.Group && (u.Label || u.Name).toLowerCase() === l.toLowerCase());
  }
  let En;
  function Cn() {
    if (!Ze?.open || !En?.isConnected) return;
    const l = En.getBoundingClientRect(), { width: u, height: h } = Ze.getBoundingClientRect(), x = 6, I = 8, j = l.left - x - u, J = l.right + x;
    let ee = j, R = l.top;
    j < I && (J + u <= window.innerWidth - I ? ee = J : (ee = l.left, R = l.bottom + x + h <= window.innerHeight - I ? l.bottom + x : l.top - x - h)), Ze.style.left = Math.max(I, Math.min(ee, window.innerWidth - u - I)) + "px", Ze.style.top = Math.max(I, Math.min(R, window.innerHeight - h - I)) + "px";
  }
  function $r(l, u) {
    En = u, Ze.classList.toggle("anchored", !!u), Ze.style.removeProperty("left"), Ze.style.removeProperty("top"), p(Qe, l, !0), p(ua, r(a), !0), p(ci, r(E)?.Target ?? 0, !0), p(Qr, [], !0), p(ot, ""), Ze.showModal(), kt().then(Cn);
  }
  function Mo() {
    !r(ne) || !r(vi) || /[\s\p{Cc}]/u.test(r(Qe)) || r(Qe).startsWith("/") || (r(ne).text = r(ne).text ? r(ne).text.trimEnd() + " " + r(Qe) + " " : r(Qe) + ": ", r(ne).error = "", Ze.close(), Or(), kt().then(() => document.getElementById("message")?.focus()));
  }
  function Ao() {
    const l = oe(r(Qe));
    r(F).delete(l) || r(F).add(l), p(F, new Set(r(F))), Ze.close();
  }
  function hi(l) {
    if (!r(vi) || !r(te) || !r(E)) return;
    if (l === "whois")
      return p(Qr, [], !0), br({
        Kind: l,
        Network: r(i),
        Buffer: r(a),
        Target: r(ci),
        Name: r(Qe)
      });
    Ze.close();
    const u = di(r(Qe));
    if (l === "query" && u) return Xt(r(i), u.ID, !0);
    Mn(l, r(te), r(E), r(Qe));
  }
  async function Mn(l, u, h, x = "") {
    p(
      we,
      {
        Kind: l,
        Network: u.ID,
        Buffer: h?.ID ?? 0,
        Target: h?.Target ?? u.JoinTarget,
        Name: x
      },
      !0
    ), p(sr, h ? u.Name + " / " + h.Name : u.Name, !0), p(ot, ""), await kt(), Re.showModal(), Re.querySelector("input")?.focus();
  }
  let en = /* @__PURE__ */ H(void 0), $e = /* @__PURE__ */ H(void 0), An = /* @__PURE__ */ fe(() => r(Pe) && r($e)?.dest.Network === r(i) && r($e)?.dest.Buffer === r(a) && r($e)?.dest.Target === r(E)?.Target);
  function _i(l, u, h) {
    if (!(!r(E) || !r(ne) || !r(Pe) || r(Se) || r(Ve) || r($e))) {
      if (u && (!u.size || u.size > 32 << 20)) {
        r(ne).error = "Choose a nonempty file up to 32 MiB.";
        return;
      }
      if (Vr(l) > 1 << 20) {
        r(ne).error = "Paste exceeds 1 MiB. Share a file instead.";
        return;
      }
      p($e, {
        dest: {
          Network: r(i),
          Buffer: r(a),
          Target: r(E).Target
        },
        name: r(E).Name,
        label: (r(E).Label || r(E).Name) + " · " + r(te)?.Name,
        initial: l,
        file: u,
        before: r(ne).text.slice(0, h?.selectionStart ?? r(ne).text.length),
        after: r(ne).text.slice(h?.selectionEnd ?? r(ne).text.length)
      });
    }
  }
  function Io(l, u, h) {
    if (!r(ne) || !r(E) || r(Se) || r(Ve)) return !0;
    if (l.files.length)
      return l.files.length !== 1 ? r(ne).error = "Share one file at a time." : _i("", l.files[0]), !0;
    const x = l.getData("text/plain");
    if (!x) return !0;
    const I = u.value.slice(0, u.selectionStart) + x + u.value.slice(u.selectionEnd);
    return !h && !ac(x, I, r(E).Name) ? !1 : (_i(x, void 0, u), !0);
  }
  function Do(l) {
    if (!r($e) || !r(An) || !r(ne)) return !1;
    const { before: u, after: h } = r($e), x = l.startsWith("https://") && u && !/\s$/.test(u) ? " " : "", I = kn(u + x + l + h);
    return Vr(I) > 4096 ? !1 : (r(ne).text = I, r(ne).error = "", r(ne).confirm = 0, r(ne).uncertain = !1, !0);
  }
  async function ca(l, u, h) {
    if (!r($e) || !r(An) || r(Se) || r(Ve)) throw Error("Conversation unavailable.");
    const { dest: x } = r($e);
    p(Se, !0);
    try {
      if (await Rr, X || !r(An) || h?.aborted) throw Error("Conversation unavailable.");
      return u ? await fetch("api/v1/upload", {
        method: "POST",
        signal: h,
        headers: {
          "X-Irkki-Session": t.session,
          "Idempotency-Key": crypto.randomUUID(),
          "Content-Type": "application/octet-stream"
        },
        body: new Blob([JSON.stringify({ ...x, ...l }) + `
`, u])
      }) : await In("send", { ...x, ...l });
    } finally {
      p(Se, !1), Dt && et();
    }
  }
  async function Lo(l) {
    const u = await ca({ Text: l }).catch(() => {
      throw Error(gt);
    });
    if (u.status === 401) return or();
    if (u.status !== 204) throw Error(u.status >= 500 ? gt : await u.text());
    et();
  }
  function In(l, u) {
    return fetch("api/v1/" + l, {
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
  async function br(l, u) {
    if (r(Se) || r(Ve) || r(d) !== "Live") return;
    p(Ve, !0), p(ot, p(Ke, ""), !0);
    const h = { ...l }, x = u?.text;
    try {
      if (await Rr, X) return;
      const I = await In("action", h);
      if (I.status === 401) return or();
      if (!I.ok) {
        p(
          ot,
          I.status === 409 && l.Kind === "query" ? "Could not open this query. Check membership and connection status. Protected chats stay in the terminal." : await I.text(),
          !0
        ), et();
        return;
      }
      if (u && u.text === x && pi(u), l.Kind === "whois") {
        p(Qr, await I.json(), !0);
        return;
      }
      l.Kind === "nick" && p(Ke, "Requested nickname " + l.Name + "."), Re.close(), Or(), (l.Kind === "query" || l.Kind === "join") && (mr = h, l.Kind === "join" && p(Ke, "Requested " + h.Name + ". Waiting for the server…"), window.setTimeout(
        () => {
          mr === h && (mr = void 0, p(Ke, "No conversation opened. Check the terminal for a server response."));
        },
        15e3
      )), et();
    } catch {
      p(ot, "No confirmation received. Check the terminal before trying again.");
    } finally {
      !Re.open && !Ze.open && r(ot) && p(Ke, r(ot), !0), p(Ve, !1), Dt && et();
    }
  }
  function pi(l, u = !1) {
    const h = l.history, x = u ? h.pending : kc(h, l);
    h.index = h.sent.length, h.pending = void 0, l.text = x?.text ?? "", l.error = "", l.uncertain = !1, l.confirm = 0;
  }
  async function Bo(l) {
    if (l.preventDefault(), !r(Pe) || r(Se) || r(Ve) || !r(E) || !r(ne)?.text.trim()) return;
    const u = r(ne);
    if (!r(te)) return;
    const h = Yu(u.text);
    if (u.error = "", h.kind === "error") {
      u.error = h.error;
      return;
    }
    let x = r(E), I = "";
    const j = {
      Network: r(i),
      Buffer: r(a),
      Target: r(E).Target
    };
    switch (h.kind) {
      case "join":
        return br(
          {
            ...j,
            Kind: "join",
            Name: h.name,
            ...r(te).JoinTarget ? { Buffer: 0, Target: r(te).JoinTarget } : {}
          },
          u
        );
      case "part": {
        const R = h.name ? r(te).Buffers?.find((K) => K.Group === r(E)?.Group && (K.Label || K.Name).toLowerCase() === h.name.toLowerCase()) : r(E);
        if (!R?.Target || R.Private) {
          u.error = "Choose a joined channel on this server.";
          return;
        }
        return window.confirm("Leave " + R.Name + " on " + r(te).Name + " in the browser and terminal?") ? br(
          {
            ...j,
            Kind: "part",
            Name: "",
            Buffer: R.ID,
            Target: R.Target
          },
          u
        ) : void 0;
      }
      case "whois":
        return $r(h.name), br({ ...j, Kind: "whois", Name: h.name }, u);
      case "nick":
        return br({ ...j, Kind: "nick", Name: h.name }, u);
      case "query":
      case "msg": {
        const R = di(h.name);
        if (R) {
          if (h.kind === "query") {
            pi(u), Xt(r(i), R.ID, !0);
            return;
          }
          x = R;
        } else {
          const K = r(Ge).find((z) => z.Nick.toLowerCase() === h.name.toLowerCase());
          if (!K || !r(te).CanQuery || K.Nick === r(E).OwnNick) {
            u.error = "Choose another member of this channel or an open private chat on the same server.";
            return;
          }
          if (I = K.Nick, u.confirm !== r(E).Target && !window.confirm("Open an unencrypted chat with " + I + " on " + (r(E).Server || r(te).Name) + (h.kind === "msg" ? " and send this message" : "") + "? It will be visible in the terminal and all signed-in browsers.")) return;
          if (h.kind === "query") return br({ ...j, Kind: "query", Name: I }, u);
        }
        break;
      }
    }
    if (!("body" in h)) return;
    const J = x.Target;
    if (!J) {
      u.error = "Conversation unavailable.";
      return;
    }
    if (u.confirm && u.confirm !== J) {
      u.confirm = 0, u.error = "Channel changed. Check the destination before sending.";
      return;
    }
    if (u.uncertain && !window.confirm("The previous message may have arrived. Send it again?")) return;
    const ee = {
      Network: r(i),
      Buffer: x.ID,
      Target: J,
      Text: h.body,
      Peer: I,
      Action: h.kind === "me",
      Confirmed: u.confirm === J
    };
    p(Se, !0);
    try {
      if (await Rr, X) return;
      const R = await In("send", ee);
      if (R.status === 401) return or();
      R.status === 204 ? (pi(u, h.kind === "msg"), h.kind === "msg" && p(Ke, "Sent to " + h.name + "."), r(a) === ee.Buffer && (p($, !0), g.scrollTop = g.scrollHeight), et()) : (u.confirm = R.status === 422 ? J : 0, u.uncertain = R.status >= 500, u.error = u.uncertain ? gt : await R.text(), R.status === 409 && et());
    } catch {
      u.uncertain = !0, u.error = gt;
    } finally {
      p(Se, !1), Dt && et();
    }
  }
  function Po() {
    r(Te) || !r(E) || (Dt = !1, p(Te, !0), p($, !1), r(E).HasOlder && r(re) < 1e3 ? p(re, r(re) + 100) : (Be = r(E).Target, p(Le, Math.min(2e3, r(Le) + 100), !0), p(re, 1e3)), et());
  }
  let gi = 0;
  function mi() {
    X || Date.now() - gi < 6e4 || (gi = Date.now(), fetch("api/v1/activity", { method: "POST" }).then((l) => {
      l.status === 401 && or();
    }).catch(() => {
      gi = 0;
    }));
  }
  let Dt = !1, Rr;
  async function Ro(l, u, h) {
    try {
      const x = await In("action", {
        Kind: "read",
        Network: l,
        Buffer: u,
        Target: h,
        Name: ""
      });
      if (x.status === 401) return or();
      !x.ok && x.status !== 409 && r(a) === u && p(Ke, "Could not update the read marker.");
    } catch {
      r(a) === u && p(Ke, "Could not update the read marker.");
    } finally {
      Rr = void 0, X || et();
    }
  }
  let Yt;
  function Oo() {
    try {
      if (!r(V).remember || X || !r(E) && !r(me)) return;
      const l = r(k) ? wt : r($) ? void 0 : Je(), u = {
        network: r(i),
        buffer: r(a),
        at: l?.line.At,
        offset: l?.offset,
        size: r(re),
        saved: r(Le),
        target: Be,
        highlights: r(me)
      };
      sessionStorage.setItem("irkki.position." + t.session, JSON.stringify(u));
    } catch {
    }
  }
  function Ho() {
    try {
      const l = "irkki.position." + t.session, u = sessionStorage.getItem(l);
      if (sessionStorage.removeItem(l), !u || !r(V).remember) return !1;
      const h = JSON.parse(u);
      return !r(nr).find((I) => I.network === h.network && I.buffer === h.buffer) && !h.highlights ? !1 : (Xt(h.highlights ? 0 : h.network, h.highlights ? 0 : h.buffer), h.at && Number.isFinite(h.offset) && (Yt = h, p(re, Number.isInteger(h.size) ? Math.min(1e3, Math.max(100, h.size)) : 100, !0), Number.isSafeInteger(h.target) && h.target > 0 && Number.isInteger(h.saved) && h.saved > 0 && (Be = h.target, p(Le, Math.min(h.saved, 2e3), !0))), !0);
    } catch {
      return !1;
    }
  }
  function qo(l) {
    if (!l.Source) return;
    const { network: u, buffer: h } = l.Source;
    Xt(u, h), p(re, 1e3), Yt = {
      network: u,
      buffer: h,
      at: l.At,
      text: l.Text,
      offset: g.clientHeight / 3,
      size: r(re),
      saved: 0,
      target: 0,
      highlights: !1
    }, et();
  }
  function Xt(l, u, h = !1) {
    Yt = void 0, p(me, u === 0), p(st, !1), p(tr, []), wt = void 0, Dt = h, mr = void 0, p(Ke, ""), p(i, l, !0), p(a, u, !0), p(re, 100), Ue = void 0, p(Le, Be = 0, !0), p(Te, !1), r(pt)[u] ??= {
      history: { sent: [], index: 0 },
      text: "",
      error: "",
      confirm: 0,
      uncertain: !1
    }, p(w, p(k, !1), !0), p(M, ""), p($, !0), et();
  }
  function Or() {
    p(w, !1), window.innerWidth <= 920 && p(y, !1);
  }
  async function bi() {
    Dt = !1, !r(k) && !r($) && (wt = Je()), p(k, !r(k)), p(M, ""), await kt(), r(k) ? r(T)?.focus() : (r($) ? g.scrollTop = g.scrollHeight : _t(wt), wt = void 0);
  }
  function Dn() {
    wt = void 0, X = !0, p(tr, []), v(), clearTimeout(A), clearTimeout(Z), ge?.close(), Ue = void 0, p($e, void 0), p(pt, {}, !0), p(n, []);
  }
  function or() {
    Dn(), location.replace("/");
  }
  async function et() {
    if (N = !0, !(Y || X)) {
      Y = !0;
      try {
        for (; N && !X; ) {
          N = !1;
          const l = r(i), u = r(a), h = r(re), x = r(Le), I = r(me), j = Ue && Ue.target === Be && Ue.count === x ? Ue : void 0, J = r(me) ? "?highlights=1" : u ? "?network=" + l + "&buffer=" + u + "&limit=" + h + (x && !j ? "&saved=" + x + "&target=" + Be : "") : "", ee = await fetch("api/v1/state" + J, { cache: "no-store", signal: AbortSignal.timeout(1e4) });
          if (ee.status === 401) return or();
          if (!ee.ok) throw Error();
          if (ee.headers.get("X-Irkki-Session") !== t.session) return or();
          const R = await ee.json();
          if (X || I !== r(me) || l !== r(i) || u !== r(a) || h !== r(re) || x !== r(Le)) continue;
          const K = R.Networks?.find((W) => W.ID === l)?.Buffers?.find((W) => W.ID === u);
          if (x && K && K.Target === Be && !K.HistoryError) {
            const W = JSON.stringify(R.Theme);
            if (j) {
              if (j.before !== K.Lines?.[0]?.At || j.theme !== W || !K.HasSaved) {
                Ue = void 0, N = !0;
                continue;
              }
              K.Lines = j.lines.concat(K.Lines ?? []), K.HasSaved = j.more;
            } else {
              const Ne = K.SavedLines ?? 0;
              Ue = {
                target: Be,
                count: x,
                before: K.Lines?.[Ne]?.At,
                theme: W,
                lines: K.Lines?.slice(0, Ne) ?? [],
                more: K.HasSaved
              };
            }
          } else Ue = void 0;
          const z = r(Te), ue = g.scrollHeight, tt = g.scrollTop, ie = !r($) && !r(k) && !Dt && !z ? Je() : void 0;
          if (p(Te, !1), c(R), p(C, R.Revision, !0), p(n, R.Networks ?? []), p(tr, R.Mentions ?? []), Be && r(E)?.Target !== Be && p(Le, Be = 0, !0), r(E)?.HistoryError ? (p(Le, Be = 0, !0), p(Ke, "Could not load saved history. Try again.")) : z && x && r(E)?.Target === Be && !Ue?.lines.length && p(Ke, "No saved messages for this channel."), mr) {
            const W = mr, Ne = r(n).find((ae) => ae.ID === W.Network), ce = Ne?.Buffers?.find((ae) => ae.ID === W.Buffer), je = Ne?.Buffers?.find((ae) => ae.Private === (W.Kind === "query") && ae.Group === (ce?.Group ?? 0) && (ae.Label || ae.Name).toLowerCase() === W.Name.toLowerCase());
            if (je) {
              Xt(W.Network, je.ID);
              continue;
            }
          }
          const ye = r(n).find((W) => W.Buffers?.length);
          if (!u && !r(me) && ye) {
            if (Ho()) continue;
            Xt(ye.ID, ye.Buffers[0].ID);
            continue;
          }
          const rt = r($) && !r(k);
          if (await kt(), Yt && Yt.buffer === r(a) && Yt.network === r(i)) {
            const W = Yt;
            Yt = void 0;
            const Ne = r(Xe).findIndex((je) => je.rows.some((ae) => ae.At === W.at && (!W.text || W.text === ae.Text))), ce = g.getElementsByClassName("msg")[Ne];
            ce ? (g.scrollTop += ce.getBoundingClientRect().top - g.getBoundingClientRect().top - (W.offset ?? 0), p($, g.scrollHeight - g.clientHeight - g.scrollTop <= 2)) : g.scrollTop = g.scrollHeight;
          } else z ? g.scrollTop = tt + Math.max(0, g.scrollHeight - ue) : rt && g ? g.scrollTop = g.scrollHeight : _t(ie);
          Dt && l === r(i) && u === r(a) && !Rr && !r(Se) && !r(Ve) && (Dt = !1, r(E)?.ReadTarget && rt && document.hasFocus() && !document.hidden && g.scrollHeight - g.clientHeight - g.scrollTop <= 2 && (Rr = Ro(l, u, r(E).ReadTarget))), p(d, ge?.readyState === WebSocket.OPEN ? "Live" : "Reconnecting…", !0);
        }
      } catch {
        wt = void 0, Dt = p(Te, !1), p(d, "Reconnecting…"), p(n, []), p(C, 0), X || window.setTimeout(et, 3e3);
      } finally {
        Y = !1;
      }
    }
  }
  function va() {
    if (X) return;
    const l = new URL("api/v1/live", location.href);
    l.protocol = location.protocol === "https:" ? "wss:" : "ws:", ge = new WebSocket(l), ge.onmessage = (u) => {
      clearTimeout(Z), Z = window.setTimeout(() => ge.close(), 35e3), p(d, "Live"), Number(u.data) !== r(C) && et();
    }, ge.onclose = () => {
      X || (Dt = !1, p(d, "Reconnecting…"), clearTimeout(Z), p(n, []), p(C, 0), et(), A = window.setTimeout(va, 3e3));
    };
  }
  Ki(() => {
    const l = new ResizeObserver(() => {
      r($) && !r(k) && !Yt && (g.scrollTop = g.scrollHeight);
    });
    l.observe(g);
    const u = new ResizeObserver(Cn);
    return u.observe(Ze), window.addEventListener("resize", Cn), () => {
      l.disconnect(), u.disconnect(), window.removeEventListener("resize", Cn);
    };
  }), Ki(() => (va(), et(), Dn));
  var da = qv();
  Oe("focus", $t, v), Oe("pointerdown", $t, mi), Oe("wheel", $t, mi), Oe("keydown", $t, (l) => {
    if (mi(), (l.ctrlKey || l.metaKey) && l.key.toLowerCase() === "k" && (l.preventDefault(), document.querySelector("dialog[open]") || rr.open()), !document.querySelector("dialog[open]")) {
      if (l.altKey && !l.ctrlKey && !l.metaKey && !l.isComposing && ["ArrowLeft", "ArrowRight"].includes(l.key)) {
        l.preventDefault();
        const u = zu(r(nr), r(a), l.key === "ArrowRight" ? 1 : -1, l.shiftKey);
        u ? Zr(u) : l.shiftKey && p(Ke, "No other unread buffers.");
      }
      l.key === "Escape" && (Or(), p(st, !1), r(k) && bi());
    }
  }), Oe("pagehide", $t, () => {
    Oo(), Dn();
  }), Oe("pageshow", $t, (l) => {
    l.persisted && location.reload();
  }), Oe("resize", $t, () => {
    p(y, window.innerWidth > 920), p(w, !1);
  });
  var ha = xe(da);
  {
    var jo = (l) => {
      var u = jc();
      P("click", u, Or), b(l, u);
    };
    L(ha, (l) => {
      (r(w) || r(y) && !r(me) && !r(E)?.Private) && l(jo);
    });
  }
  var _a = m(ha, 2);
  {
    var zo = (l) => {
      yc(l, {
        get file() {
          return r($e).file;
        },
        get initial() {
          return r($e).initial;
        },
        get target() {
          return r($e).name;
        },
        get label() {
          return r($e).label;
        },
        get valid() {
          return r(An);
        },
        upload: ca,
        send: Lo,
        insert: Do,
        expired: or,
        close: () => {
          p($e, void 0), kt().then(() => document.getElementById("message")?.focus());
        }
      });
    };
    L(_a, (l) => {
      r($e) && l(zo);
    });
  }
  var Ln = m(_a, 2);
  let pa;
  var ga = q(Ln);
  os(ga, {
    left: !0,
    get width() {
      return r(V).buffers;
    },
    set width(l) {
      r(V).buffers = l;
    }
  });
  var ma = m(ga, 2), ba = m(q(ma), 2), Uo = m(ba, 2), wa = q(Uo), Ko = m(wa, 1, !0), ya = m(ma, 2);
  {
    const l = (u, h = ys) => {
      const x = /* @__PURE__ */ fe(() => h().reduce((R, K) => R + Me(K), 0)), I = /* @__PURE__ */ fe(() => h().some((R) => R.Highlights > 0));
      var j = er(), J = xe(j);
      {
        var ee = (R) => {
          var K = _s(), z = O(K);
          D(() => {
            ft(K, 1, yt({ count: !0, hot: r(I) })), B(z, `${r(x) ?? ""}${r(I) ? "!" : ""}`);
          }), b(R, K);
        };
        L(J, (R) => {
          (r(x) || r(I)) && R(ee);
        });
      }
      b(u, j);
    };
    var tn = q(ya), Fo = m(q(tn), 2);
    {
      var Go = (u) => {
        var h = zc(), x = O(h);
        D(() => B(x, `${r(Br) ?? ""}!`)), b(u, h);
      };
      L(Fo, (u) => {
        r(Br) && u(Go);
      });
    }
    var Wo = m(tn, 2);
    it(Wo, 17, () => r(n), (u) => u.ID, (u, h) => {
      var x = Vc(), I = xe(x), j = q(I), J = q(j), ee = O(J, !0), R = m(J, 2);
      {
        var K = (ce) => {
          var je = Uc();
          b(ce, je);
        };
        L(R, (ce) => {
          r(h).Connected || ce(K);
        });
      }
      var z = m(R, 2);
      {
        var ue = (ce) => {
          l(ce, () => r(h).Buffers ?? []);
        }, tt = /* @__PURE__ */ fe(() => r(de).has(r(h).ID));
        L(z, (ce) => {
          r(tt) && ce(ue);
        });
      }
      var ie = m(j, 2);
      {
        var ye = (ce) => {
          var je = Kc();
          D(() => he(je, "aria-label", "Join channel on " + r(h).Name)), P("click", je, () => Mn("join", r(h), void 0, "#")), b(ce, je);
        };
        L(ie, (ce) => {
          r(h).JoinTarget && ce(ye);
        });
      }
      var rt = m(I, 2);
      {
        var W = (ce) => {
          var je = er(), ae = xe(je);
          it(
            ae,
            17,
            () => ir(r(h)),
            (U) => U[0].Group,
            (U, G) => {
              const le = /* @__PURE__ */ fe(() => r(G)[0].Group);
              var se = Wc(), mt = xe(se);
              {
                var yr = (Ye) => {
                  var bt = Fc(), lr = q(bt), kr = O(lr, !0), lt = m(lr, 2);
                  {
                    var qt = (jt) => {
                      l(jt, () => r(G));
                    }, fr = /* @__PURE__ */ fe(() => r(de).has(r(le)));
                    L(lt, (jt) => {
                      r(fr) && jt(qt);
                    });
                  }
                  D(
                    (jt) => {
                      he(bt, "aria-expanded", jt), B(kr, r(G)[0].Server);
                    },
                    [() => !r(de).has(r(le))]
                  ), P("click", bt, () => ht(r(le))), b(Ye, bt);
                };
                L(mt, (Ye) => {
                  r(le) && Ye(yr);
                });
              }
              var Fe = m(mt, 2);
              {
                var Lt = (Ye) => {
                  var bt = er(), lr = xe(bt);
                  it(lr, 17, () => r(G), (kr) => kr.ID, (kr, lt) => {
                    var qt = Gc(), fr = q(qt), jt = O(fr), ki = m(fr, 2);
                    l(ki, () => [r(lt)]), D(() => {
                      ft(qt, 1, yt({
                        channel: !0,
                        nested: !!r(le),
                        active: r(a) === r(lt).ID,
                        flagged: r(lt).Highlights > 0,
                        muted: r(lt).Muted
                      })), he(qt, "aria-current", r(a) === r(lt).ID ? "page" : void 0), he(qt, "title", r(lt).Name + (r(lt).Muted ? " · muted" : "")), B(jt, `${(r(lt).Label || r(lt).Name) ?? ""}${r(lt).Muted ? " · muted" : ""}`);
                    }), P("click", qt, () => Xt(r(h).ID, r(lt).ID, !0)), b(kr, qt);
                  }), b(Ye, bt);
                }, Bt = /* @__PURE__ */ fe(() => !r(de).has(r(le)));
                L(Fe, (Ye) => {
                  r(Bt) && Ye(Lt);
                });
              }
              b(U, se);
            },
            (U) => {
              var G = Jc(), le = O(G, !0);
              D(() => B(le, r(h).Connected ? "No visible channels" : "Offline")), b(U, G);
            }
          ), b(ce, je);
        }, Ne = /* @__PURE__ */ fe(() => !r(de).has(r(h).ID));
        L(rt, (ce) => {
          r(Ne) && ce(W);
        });
      }
      D(
        (ce) => {
          he(j, "aria-expanded", ce), B(ee, r(h).Name);
        },
        [() => !r(de).has(r(h).ID)]
      ), P("click", j, () => ht(r(h).ID)), b(u, x);
    }), D(() => {
      ft(tn, 1, yt({ highlights: !0, active: r(me) })), he(tn, "aria-current", r(me) ? "page" : void 0);
    }), P("click", tn, () => {
      Or(), Xt(0, 0);
    });
  }
  var Jo = m(ya, 2), wi = q(Jo), Vo = m(q(wi)), Yo = O(Vo, !0), ka = m(wi, 2), xa = m(ka, 2);
  {
    var Xo = (l) => {
      var u = Yc();
      D(() => {
        he(u, "title", r(o) ? "Disable notifications" : "Enable highlight and private message notifications"), he(u, "aria-pressed", r(o));
      }), P("click", u, _), b(l, u);
    };
    L(xa, (l) => {
      s && l(Xo);
    });
  }
  var Sa = m(xa, 2), Ta = m(Ln, 2), Na = q(Ta), Ea = q(Na), Ca = m(Ea, 2), Zo = O(Ca), Ma = m(Ca, 2);
  {
    var Qo = (l) => {
      var u = Xc(), h = q(u), x = O(h, !0);
      D(() => {
        he(u, "aria-expanded", r(st)), he(u, "title", r(E).Topic), B(x, r(E).Topic);
      }), P("click", u, () => p(st, !r(st))), b(l, u);
    };
    L(Ma, (l) => {
      r(E)?.Topic && l(Qo);
    });
  }
  var yi = m(Ma, 2), Aa = m(yi, 2);
  {
    var $o = (l) => {
      var u = Zc();
      D(() => he(u, "aria-pressed", r(y))), P("click", u, () => p(y, !r(y))), b(l, u);
    };
    L(Aa, (l) => {
      !r(me) && !r(E)?.Private && l($o);
    });
  }
  var el = m(Aa, 2);
  {
    var tl = (l) => {
      var u = $c(), h = xe(u);
      {
        var x = (j) => {
          var J = Qc();
          P("click", J, () => r(te) && Mn("join", r(te), r(E), "#")), b(j, J);
        };
        L(h, (j) => {
          r(te).JoinTarget || j(x);
        });
      }
      var I = m(h, 2);
      P("click", I, () => r(te) && Mn("part", r(te), r(E))), b(l, u);
    };
    L(el, (l) => {
      r(te) && r(E) && r(Pe) && !r(E).Private && l(tl);
    });
  }
  var Ia = m(Na, 2);
  {
    var rl = (l) => {
      var u = tv();
      it(u, 21, () => hs(r(E).Topic), Nt, (h, x) => {
        var I = er(), j = xe(I);
        {
          var J = (R) => {
            var K = ev(), z = O(K, !0);
            D(() => {
              he(K, "href", r(x).href), B(z, r(x).Text);
            }), b(R, K);
          }, ee = (R) => {
            var K = Zt();
            D(() => B(K, r(x).Text)), b(R, K);
          };
          L(j, (R) => {
            r(x).href ? R(J) : R(ee, -1);
          });
        }
        b(h, I);
      }), b(l, u);
    };
    L(Ia, (l) => {
      r(st) && r(E)?.Topic && l(rl);
    });
  }
  var Da = m(Ia, 2);
  {
    var nl = (l) => {
      var u = rv(), h = q(u), x = m(h);
      D(() => B(h, r(Ke))), P("click", x, () => {
        p(Ke, ""), mr = void 0;
      }), b(l, u);
    };
    L(Da, (l) => {
      r(Ke) && l(nl);
    });
  }
  var La = m(Da, 2);
  {
    var il = (l) => {
      var u = nv(), h = q(u);
      Et(h, (J) => p(T, J), () => r(T));
      var x = m(h, 2), I = O(x), j = m(x);
      D(() => B(I, `${r(We).length ?? ""} matches`)), yn(h, () => r(M), (J) => p(M, J)), P("click", j, bi), b(l, u);
    };
    L(La, (l) => {
      r(k) && l(il);
    });
  }
  var wr = m(La, 2);
  let Ba;
  var Pa = q(wr);
  {
    var al = (l) => {
      var u = iv(), h = O(u, !0);
      D(() => {
        u.disabled = r(Te), B(h, r(Te) ? "Loading…" : "Load older messages");
      }), P("click", u, Po), b(l, u);
    };
    L(Pa, (l) => {
      r(E) && (r(E).HasOlder && r(re) < 1e3 || r(E).HasSaved && r(Le) < 2e3) && l(al);
    });
  }
  var sl = m(Pa, 2);
  it(
    sl,
    17,
    () => r(Xe),
    Nt,
    (l, u, h) => {
      const x = /* @__PURE__ */ fe(() => r(u).first.Nick ?? "");
      var I = _v(), j = xe(I);
      {
        var J = (U) => {
          var G = av(), le = O(G, !0);
          D(() => B(le, r(u).date)), b(U, G);
        };
        L(j, (U) => {
          (!h || r(u).date !== r(Xe)[h - 1].date) && U(J);
        });
      }
      var ee = m(j, 2);
      {
        var R = (U) => {
          var G = sv();
          b(U, G);
        };
        L(ee, (U) => {
          h === r(dt) && U(R);
        });
      }
      var K = m(ee, 2), z = q(K);
      {
        var ue = (U) => {
          var G = ov(), le = O(G, !0);
          D(
            (se, mt) => {
              he(G, "title", se), B(le, mt);
            },
            [
              () => r(u).time.toLocaleString(),
              () => r(Ce).format(r(u).time)
            ]
          ), b(U, G);
        };
        L(z, (U) => {
          r(V).timestamps !== "Off" && U(ue);
        });
      }
      var tt = m(z, 2);
      {
        var ie = (U) => {
          var G = _s(), le = O(G, !0);
          D(
            (se) => {
              ft(G, 1, se), B(le, r(x) || "·");
            },
            [() => "nick " + Q(r(x))]
          ), b(U, G);
        }, ye = (U) => {
          var G = lv(), le = O(G, !0);
          D(
            (se) => {
              ft(G, 1, se), he(G, "title", r(x)), B(le, r(x));
            },
            [() => "nick " + Q(r(x))]
          ), P("click", G, (se) => $r(r(x), se.currentTarget)), P("contextmenu", G, (se) => {
            se.preventDefault(), $r(r(x), se.currentTarget);
          }), b(U, G);
        }, rt = (U) => {
          var G = fv(), le = O(G, !0);
          D(() => B(le, r(u).first.Mode ? "--" : "·")), b(U, G);
        };
        L(tt, (U) => {
          r(u).first.Source ? U(ie) : r(x) ? U(ye, 1) : U(rt, -1);
        });
      }
      var W = m(tt, 2);
      {
        var Ne = (U) => {
          var G = uv(), le = O(G, !0);
          D(() => B(le, r(u).first.Source.label)), P("click", G, () => qo(r(u).first)), b(U, G);
        };
        L(W, (U) => {
          r(u).first.Source && U(Ne);
        });
      }
      var ce = m(W, 2);
      {
        var je = (U) => {
          var G = vv();
          it(G, 21, () => r(u).rows, Nt, (le, se) => {
            var mt = cv();
            it(mt, 21, () => qc(r(se)), Nt, (yr, Fe) => {
              var Lt = ps();
              let Bt;
              var Ye = O(Lt, !0);
              D(() => {
                ft(Lt, 1, yt({
                  painted: r(Fe).painted,
                  bold: r(Fe).run.Bold,
                  italic: r(Fe).run.Italic,
                  underline: r(Fe).run.Underline,
                  strike: r(Fe).run.Strike
                })), Bt = nn(Lt, "", Bt, {
                  width: "calc(var(--cell) * " + r(Fe).width + ")",
                  "--ink-cell": r(Fe).run.ArtFG ?? r(Fe).run.FG ?? "var(--ink)",
                  background: r(Fe).background
                }), B(Ye, r(Fe).text);
              }), b(yr, Lt);
            }), b(le, mt);
          }), b(U, G);
        }, ae = (U) => {
          var G = hv();
          it(G, 21, () => hs(fa(r(u).first), r(u).first.Runs), Nt, (le, se) => {
            var mt = er(), yr = xe(mt);
            {
              var Fe = (Bt) => {
                var Ye = dv(), bt = xe(Ye), lr = O(bt, !0), kr = m(bt);
                {
                  var lt = (fr) => {
                    var jt = er(), ki = xe(jt);
                    es(ki, () => r(se).href, (ml) => {
                      Bc(ml, {
                        get href() {
                          return r(se).href;
                        }
                      });
                    }), b(fr, jt);
                  }, qt = /* @__PURE__ */ fe(() => r(V).previews && Pc(r(se).href));
                  L(kr, (fr) => {
                    r(qt) && fr(lt);
                  });
                }
                D(() => {
                  he(bt, "href", r(se).href), B(lr, r(se).Text);
                }), b(Bt, Ye);
              }, Lt = (Bt) => {
                var Ye = ps();
                let bt;
                var lr = O(Ye, !0);
                D(() => {
                  ft(Ye, 1, yt({
                    bold: r(se).Bold,
                    italic: r(se).Italic,
                    underline: r(se).Underline,
                    strike: r(se).Strike
                  })), bt = nn(Ye, "", bt, { color: r(se).FG, "background-color": r(se).BG }), B(lr, r(se).Text);
                }), b(Bt, Ye);
              };
              L(yr, (Bt) => {
                r(se).href ? Bt(Fe) : Bt(Lt, -1);
              });
            }
            b(le, mt);
          }), b(U, G);
        };
        L(ce, (U) => {
          r(u).art ? U(je) : U(ae, -1);
        });
      }
      D(() => ft(K, 1, yt({
        msg: !0,
        mention: r(u).highlight,
        event: !r(x),
        mode: r(u).first.Mode
      }))), b(l, I);
    },
    (l) => {
      var u = pv(), h = q(u);
      {
        var x = (z) => {
          var ue = Zt();
          D(() => B(ue, r(d))), b(z, ue);
        }, I = (z) => {
          var ue = Zt("No matching messages");
          b(z, ue);
        }, j = (z) => {
          var ue = Zt("No recent highlights.");
          b(z, ue);
        }, J = (z) => {
          var ue = Zt("No recent messages in this conversation.");
          b(z, ue);
        }, ee = (z) => {
          var ue = Zt("Select a channel to read its messages.");
          b(z, ue);
        }, R = /* @__PURE__ */ fe(() => r(n).some((z) => z.Buffers?.length)), K = (z) => {
          var ue = Zt("Join a channel from the network list or your Irkki terminal.");
          b(z, ue);
        };
        L(h, (z) => {
          r(C) ? r(M) ? z(I, 1) : r(me) ? z(j, 2) : r(E) ? z(J, 3) : r(R) ? z(ee, 4) : z(K, -1) : z(x);
        });
      }
      b(l, u);
    }
  ), Et(wr, (l) => g = l, () => g);
  var Ra = m(wr, 2);
  {
    var ol = (l) => {
      var u = gv();
      P("click", u, () => {
        p($, !0), g.scrollTop = g.scrollHeight;
      }), b(l, u);
    };
    L(Ra, (l) => {
      r(E) && !r(k) && !r($) && l(ol);
    });
  }
  var Oa = m(Ra, 2);
  {
    var ll = (l) => {
      var u = mv(), h = O(u, !0);
      D(() => B(h, r(E).Typing)), b(l, u);
    };
    L(Oa, (l) => {
      r(V).typing && r(E)?.Typing && l(ll);
    });
  }
  var fl = m(Oa, 2);
  {
    var ul = (l) => {
      var u = yv(), h = xe(u);
      {
        var x = (ie) => {
          var ye = bv(), rt = O(ye, !0);
          D(() => B(rt, r(ne).error)), b(ie, ye);
        };
        L(h, (ie) => {
          r(ne).error && ie(x);
        });
      }
      var I = m(h, 2), j = q(I);
      es(j, () => r(a), (ie) => {
        {
          let ye = /* @__PURE__ */ fe(() => r(Se) || r(Ve)), rt = /* @__PURE__ */ fe(() => r(E).Label || r(E).Name);
          Ac(ie, {
            transfer: Io,
            get members() {
              return r(Ge);
            },
            get sending() {
              return r(ye);
            },
            get nick() {
              return r(E).OwnNick;
            },
            get name() {
              return r(rt);
            },
            get draft() {
              return r(pt)[r(a)];
            },
            set draft(W) {
              r(pt)[r(a)] = W;
            }
          });
        }
      });
      var J = m(j, 2);
      Et(J, (ie) => p(en, ie), () => r(en));
      var ee = m(J, 2), R = m(ee, 2), K = q(R);
      {
        var z = (ie) => {
          var ye = Zt("Sending…");
          b(ie, ye);
        }, ue = (ie) => {
          var ye = Zt("Confirm");
          b(ie, ye);
        }, tt = (ie) => {
          var ye = wv();
          b(ie, ye);
        };
        L(K, (ie) => {
          r(Se) ? ie(z) : r(ne).confirm ? ie(ue, 1) : ie(tt, -1);
        });
      }
      D(
        (ie) => {
          ee.disabled = r(Se) || r(Ve), R.disabled = ie, he(R, "aria-label", r(ne).confirm ? "Confirm send" : "Send");
        },
        [
          () => r(Se) || r(Ve) || !r(ne).text.trim()
        ]
      ), Oe("submit", I, Bo), P("change", J, () => {
        const ie = r(en).files?.[0];
        r(en).value = "", ie && _i("", ie);
      }), P("click", ee, () => r(en)?.click()), b(l, u);
    }, cl = (l) => {
      var u = xv(), h = q(u), x = O(h, !0), I = m(h, 2);
      {
        var j = (J) => {
          var ee = kv(), R = O(ee);
          D(() => B(R, `${r(We).length ?? ""} messages`)), b(J, ee);
        };
        L(I, (J) => {
          r(E) && J(j);
        });
      }
      D(() => B(x, r(d) !== "Live" ? r(d) : r(te) && !r(te).Connected ? "Network offline" : "Read only")), b(l, u);
    };
    L(fl, (l) => {
      r(Pe) && r(ne) && r(E) ? l(ul) : l(cl, -1);
    });
  }
  var Ha = m(Ta, 2);
  {
    var vl = (l) => {
      var u = Nv();
      let h;
      var x = q(u);
      os(x, {
        get width() {
          return r(V).members;
        },
        set width(K) {
          r(V).members = K;
        }
      });
      var I = m(x, 2), j = m(q(I)), J = O(j, !0), ee = m(j), R = m(I, 2);
      it(
        R,
        21,
        () => r(Ge),
        Nt,
        (K, z) => {
          var ue = Sv(), tt = q(ue), ie = O(tt, !0), ye = m(tt), rt = O(ye, !0);
          D(
            (W, Ne, ce) => {
              ft(ue, 1, W), he(ue, "title", r(z).Nick + (r(z).Away ? " · Away" : "")), he(ue, "aria-label", r(z).Nick + (r(z).Away ? " (away)" : "")), ft(tt, 1, Ne), B(ie, r(z).Prefix), ft(ye, 1, ce), B(rt, r(z).Nick);
            },
            [
              () => yt({
                ignored: r(F).has(oe(r(z).Nick)),
                absent: r(z).Away
              }),
              () => yt(Q(r(z).Nick)),
              () => yt(Q(r(z).Nick))
            ]
          ), P("click", ue, (W) => $r(r(z).Nick, W.currentTarget)), P("contextmenu", ue, (W) => {
            W.preventDefault(), $r(r(z).Nick, W.currentTarget);
          }), b(K, ue);
        },
        (K) => {
          var z = Tv();
          b(K, z);
        }
      ), D(() => {
        h = nn(u, "", h, { "--members": r(V).members + "px" }), B(J, r(Ge).length);
      }), P("click", ee, () => p(y, !1)), b(l, u);
    };
    L(Ha, (l) => {
      r(y) && !r(me) && !r(E)?.Private && l(vl);
    });
  }
  var Bn = m(Ha, 2), dl = q(Bn);
  {
    var hl = (l) => {
      var u = Av(), h = q(u), x = O(h, !0), I = m(h, 2), j = O(I, !0), J = m(I, 2);
      {
        var ee = (W) => {
          var Ne = Ev(), ce = m(q(Ne));
          yn(ce, () => r(we).Name, (je) => r(we).Name = je), b(W, Ne);
        }, R = (W) => {
          var Ne = Cv();
          b(W, Ne);
        }, K = (W) => {
          var Ne = Mv();
          b(W, Ne);
        };
        L(J, (W) => {
          r(we).Kind === "join" ? W(ee) : r(we).Kind === "part" ? W(R, 1) : r(we).Kind === "query" && W(K, 2);
        });
      }
      var z = m(J, 2);
      {
        var ue = (W) => {
          var Ne = gs(), ce = O(Ne, !0);
          D(() => B(ce, r(ot))), b(W, Ne);
        };
        L(z, (W) => {
          r(ot) && W(ue);
        });
      }
      var tt = m(z, 2), ie = q(tt), ye = m(ie, 2), rt = O(ye, !0);
      D(() => {
        B(x, r(we).Kind === "join" ? "Join channel" : r(we).Kind === "part" ? "Leave channel?" : (r(we).Kind === "query" ? "Message" : ar[r(we).Kind]) + " " + r(we).Name + "?"), B(j, r(sr)), ie.disabled = r(Ve), ye.disabled = r(Ve) || r(Se) || r(d) !== "Live", B(rt, r(we).Kind === "join" ? "Join" : r(we).Kind === "part" ? "Leave" : r(we).Kind === "query" ? "Open chat" : "Confirm");
      }), Oe("submit", u, (W) => {
        W.preventDefault(), r(we) && br(r(we));
      }), P("click", ie, () => Re.close()), b(l, u);
    };
    L(dl, (l) => {
      r(we) && l(hl);
    });
  }
  Et(Bn, (l) => Re = l, () => Re);
  var qa = m(Bn, 2);
  Et(
    Ju(qa, {
      get notify() {
        return r(o);
      },
      toggle: _,
      get supported() {
        return s;
      },
      get prefs() {
        return r(V);
      },
      set prefs(l) {
        p(V, l, !0);
      }
    }),
    (l) => ke = l,
    () => ke
  );
  var ja = m(qa, 2);
  Et(
    tc(ja, {
      get items() {
        return r(Nn);
      },
      get current() {
        return r(a);
      },
      select: Zr
    }),
    (l) => rr = l,
    () => rr
  );
  var Pn = m(ja, 2), za = q(Pn), Ua = q(za), Ka = m(Ua), _l = m(za, 2);
  {
    var pl = (l) => {
      var u = Ov(), h = xe(u), x = O(h), I = m(h, 2);
      {
        var j = (ee) => {
          var R = Iv();
          b(ee, R);
        }, J = (ee) => {
          var R = Rv(), K = xe(R);
          {
            var z = (ae) => {
              var U = Dv(), G = O(U, !0);
              D((le) => B(G, le), [() => r(Qr).join(`
`)]), b(ae, U);
            };
            L(K, (ae) => {
              r(Qr).length && ae(z);
            });
          }
          var ue = m(K, 2);
          {
            var tt = (ae) => {
              var U = gs(), G = O(U, !0);
              D(() => B(G, r(ot))), b(ae, U);
            };
            L(ue, (ae) => {
              r(ot) && ae(tt);
            });
          }
          var ie = m(ue, 2), ye = q(ie);
          {
            var rt = (ae) => {
              var U = Bv(), G = xe(U), le = m(G, 2), se = m(le, 2);
              {
                var mt = (Fe) => {
                  var Lt = Lv();
                  P("click", Lt, () => hi("query")), b(Fe, Lt);
                }, yr = /* @__PURE__ */ fe(() => !r(E)?.Private && r(Qe) !== r(E)?.OwnNick && (di(r(Qe)) || r(te)?.CanQuery && r(Pr)));
                L(se, (Fe) => {
                  r(yr) && Fe(mt);
                });
              }
              D(() => G.disabled = !!r(ne)?.confirm || r(ne)?.uncertain), P("click", G, Mo), P("click", le, () => hi("whois")), b(ae, U);
            };
            L(ye, (ae) => {
              r(Pe) && !r(Se) && ae(rt);
            });
          }
          var W = m(ye, 2);
          {
            var Ne = (ae) => {
              var U = ms(), G = O(U);
              D((le) => B(G, `${le ?? ""} in this tab`), [
                () => r(F).has(oe(r(Qe))) ? "Unignore" : "Ignore"
              ]), P("click", U, Ao), b(ae, U);
            };
            L(W, (ae) => {
              r(Qe) !== r(E)?.OwnNick && !r(E)?.Private && ae(Ne);
            });
          }
          var ce = m(ie, 2);
          {
            var je = (ae) => {
              var U = Pv();
              it(
                U,
                21,
                () => [
                  r(Pr).Prefix?.includes("@") ? "deop" : "op",
                  r(Pr).Prefix?.includes("+") ? "devoice" : "voice",
                  "kick"
                ],
                Nt,
                (G, le) => {
                  var se = ms(), mt = O(se, !0);
                  D(() => B(mt, r(le))), P("click", se, () => hi(r(le))), b(G, se);
                }
              ), b(ae, U);
            };
            L(ce, (ae) => {
              r(Co) && r(Pe) && !r(Se) && r(Pr) && ae(je);
            });
          }
          b(ee, R);
        };
        L(I, (ee) => {
          r(Ve) ? ee(j) : ee(J, -1);
        });
      }
      D(() => B(x, `${r(te)?.Name ?? ""} / ${r(E)?.Name ?? ""}${r(Pr)?.Away ? " · Away" : ""}`)), b(l, u);
    }, gl = (l) => {
      var u = Hv();
      b(l, u);
    };
    L(_l, (l) => {
      r(vi) ? l(pl) : l(gl, -1);
    });
  }
  Et(Pn, (l) => Ze = l, () => Ze), D(() => {
    ft(Ln, 1, yt({ open: r(w) })), pa = nn(Ln, "", pa, { "--buffers": r(V).buffers + "px" }), ft(wa, 1, yt({ away: r(d) !== "Live" })), B(Ko, r(d)), he(wi, "title", "Browser session " + t.session), B(Yo, t.session), ft(Sa, 1, yt({ push: !s })), B(Zo, `${r(E)?.Private ? "@" : ""}${(r(me) ? "Highlights" : r(E)?.Name ?? "Channels") ?? ""}`), he(yi, "aria-pressed", r(k)), he(wr, "data-density", r(V).density), he(wr, "data-time", r(V).timestamps), Ba = nn(wr, "", Ba, { "--font": r(V).font + "px" }), B(Ua, r(Qe)), Ka.disabled = r(Ve);
  }), P("click", ba, () => rr.open()), P("click", ka, () => ke.open()), Oe("submit", Sa, Dn), P("click", Ea, () => {
    p(w, !0), p(y, !1);
  }), P("click", yi, bi), Oe("scroll", wr, () => {
    r(k) || p($, g.scrollHeight - g.clientHeight - g.scrollTop <= 2);
  }), Oe("cancel", Bn, (l) => {
    r(Ve) && l.preventDefault();
  }), Oe("close", Pn, () => En = void 0), Oe("cancel", Pn, (l) => {
    r(Ve) && l.preventDefault();
  }), P("click", Ka, () => Ze.close()), b(e, da), Dr();
}
Lr(["click", "contextmenu", "change"]);
const Fi = document.getElementById("chat");
Fi.replaceChildren();
hu(jv, { target: Fi, props: { session: Fi.dataset.session } });
