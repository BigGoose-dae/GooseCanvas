import { useRef, useState, useEffect, useCallback, useMemo } from "react";
import { request } from "../api/client";
import { useLanguage } from "../i18n/LanguageContext";
import {
  applyGroupPositions,
  bounds,
  cleanGroups,
  dropMembers,
  dropTarget,
  groupId,
  resize,
} from "../utils/canvasGroups";

export function useCanvasGroups({
  nodes,
  setNodes,
  workspaceId,
  queue,
  notify,
  clear,
  merge,
  rawRef,
}) {
  const { t } = useLanguage();
  const [groups, setGroups] = useState([]);
  const [active, setActive] = useState(null);
  const [motion, setMotion] = useState(null);
  const [status, setStatus] = useState("saved");
  const [busy, setBusy] = useState(false);
  const [hover, setHover] = useState({});
  const timers = useRef({});
  const state = useRef({});
  const load = useCallback((data, items) => {
    const next = cleanGroups(data?.groups || [], items);
    state.current = {
      revision: data?.revision || 0,
      queue: Promise.resolve(),
      confirmed: next,
      pending: 0,
    };
    setStatus("saved");
    setGroups(next);
    setActive(null);
    setBusy(false);
  }, []);
  const selected = useMemo(() => nodes.filter((n) => n.selected), [nodes]);
  const current = groups.find((g) => g.id === active);
  const byId = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const members = (g) => g.ids.map((id) => byId.get(id)).filter(Boolean);
  const membership = useMemo(() => {
    const map = new Map();
    for (const g of groups) g.ids.forEach((id, i) => map.set(id, { g, i }));
    return map;
  }, [groups]);
  function select(id) {
    setActive(id);
    clear();
    setNodes((list) =>
      list.map((n) => (n.selected ? { ...n, selected: false } : n)),
    );
  }
  function save(next, positions, copyId) {
    const s = state.current;
    if (busy || s.failed) return;
    setGroups(next);
    if (copyId) setBusy(true);
    s.pending++;
    setStatus("saving");
    const newId = copyId ? groupId() : undefined;
    // Let older node writes finish before committing the frame and its coordinates.
    const wait =
      positions || copyId
        ? queue.flushAll().then(
            () => null,
            (err) => err,
          )
        : null;
    s.queue = s.queue
      .then(async () => {
        if (s !== state.current || s.failed) return;
        const error = await wait;
        if (error) throw error;
        const result = await request("/workspaces/" + workspaceId + "/groups", {
          method: "PUT",
          body: JSON.stringify({
            groups: next,
            revision: s.revision,
            positions,
            copyId,
            newId,
          }),
        });
        if (s !== state.current) return;
        s.revision = result.revision;
        s.confirmed = result.groups;
        if (copyId) {
          merge(result.nodes, result.edges || []);
          setGroups(result.groups);
          setActive(newId);
        }
      })
      .catch((err) => {
        if (s !== state.current) return;
        s.failed = true;
        setGroups(s.confirmed);
        notify(err.message + " · " + t("groupReload"));
      })
      .finally(() => {
        s.pending--;
        if (s === state.current && !s.pending)
          setStatus(s.failed ? "error" : "saved");
        if (copyId) setBusy(false);
      });
  }
  async function flush() {
    const s = state.current;
    while (s.pending) await s.queue;
    if (s.failed) throw new Error(t("groupReload"));
  }
  useEffect(() => {
    const warn = (e) => {
      if (state.current.pending) {
        e.preventDefault();
        e.returnValue = "";
      }
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, []);
  useEffect(() => {
    if (busy || !groups.length) return;
    const next = cleanGroups(groups, nodes);
    if (
      next.length !== groups.length ||
      next.some((g, i) => g.ids.length !== groups[i].ids.length)
    )
      save(next);
  }, [nodes, groups, busy]);
  function create() {
    if (selected.length < 2 || busy) return;
    if (selected.some((n) => membership.has(n.id)))
      return notify(t("groupConflict"));
    let i = 1;
    while (groups.some((g) => g.name === t("groupName") + " " + i)) i++;
    const ids = selected
      .slice()
      .sort(
        (a, b) => a.position.y - b.position.y || a.position.x - b.position.x,
      )
      .map((n) => n.id);
    const g = {
      id: groupId(),
      name: t("groupName") + " " + i,
      ids,
      ...bounds(selected),
      color: "#879e78",
    };
    save([...groups, g]);
    select(g.id);
  }
  function patch(g, change) {
    save(
      groups.map((item) => (item.id === g.id ? { ...item, ...change } : item)),
    );
  }
  function split() {
    if (!current || current.locked || busy) return;
    save(groups.filter((g) => g !== current));
    setActive(null);
    setNodes((list) =>
      list.map((n) => ({ ...n, selected: current.ids.includes(n.id) })),
    );
  }
  function layout(changes, positions) {
    if (busy) return;
    for (const [id, p] of Object.entries(positions)) {
      const node = rawRef.current.get(id);
      if (node) rawRef.current.set(id, { ...node, posX: p.x, posY: p.y });
    }
    // React Flow queues its drag-end changes before this callback.
    setNodes((latest) => applyGroupPositions(latest, positions));
    save(
      changes.map((g) =>
        g.locked || !g.ids.some((id) => positions[id])
          ? g
          : resize(
              g,
              "nw",
              0,
              0,
              bounds(
                members(g).map((n) =>
                  positions[n.id] ? { ...n, position: positions[n.id] } : n,
                ),
                16,
              ),
            ),
      ),
      positions,
    );
  }
  function resetHover() {
    Object.values(timers.current).forEach((t) => clearTimeout(t.timer));
    timers.current = {};
  }
  useEffect(() => resetHover, []);
  function drag(items) {
    for (const n of items) {
      const target = dropTarget(groups, n);
      const id = target && !target.ids.includes(n.id) ? target.id : null;
      const prev = timers.current[n.id];
      if (prev?.id === id) continue;
      clearTimeout(prev?.timer);
      const entry = { id };
      timers.current[n.id] = entry;
      setHover((h) => ({
        ...h,
        [n.id]:
          !target && groups.some((g) => g.ids.includes(n.id)) ? "out" : null,
      }));
      if (id)
        entry.timer = setTimeout(() => {
          entry.ready = id;
          setHover((h) => ({ ...h, [n.id]: id }));
        }, 250);
    }
  }
  function drop(items) {
    const ready = Object.fromEntries(
      Object.entries(timers.current).map(([key, t]) => [key, t.ready]),
    );
    resetHover();
    setHover({});
    const next = dropMembers(groups, items, ready);
    if (JSON.stringify(next) === JSON.stringify(groups)) return false;
    layout(next, Object.fromEntries(items.map((n) => [n.id, n.position])));
    return true;
  }
  function copy(g) {
    save(groups, undefined, g.id);
  }
  useEffect(() => {
    const keydown = (e) => {
      if (
        busy ||
        e.target.closest?.("input,textarea,select,[contenteditable=true]") ||
        document.querySelector(".cg-mask")
      )
        return;
      const mod = e.metaKey || e.ctrlKey,
        key = e.key.toLowerCase();
      if (mod && key === "g") {
        e.preventDefault();
        if (e.shiftKey) split();
        else create();
      } else if (
        current &&
        ((mod && key === "d") || ["Delete", "Backspace"].includes(e.key))
      ) {
        e.preventDefault();
        e.stopPropagation();
        if (mod && key === "d") copy(current);
        else split();
      } else if (e.key === "Escape") setActive(null);
    };
    window.addEventListener("keydown", keydown, true);
    return () => window.removeEventListener("keydown", keydown, true);
  });
  return {
    groups,
    active,
    current,
    select,
    setActive,
    create,
    split,
    patch,
    save,
    load,
    status,
    busy,
    async connect(target, sources) {
      setBusy(true);
      try {
        await flush();
        const edges = await request(
          "/workspaces/" + workspaceId + "/groups/" + current.id + "/edges",
          {
            method: "POST",
            body: JSON.stringify({
              target,
              sources,
              revision: state.current.revision,
            }),
          },
        );
        merge([], edges);
      } catch (error) {
        notify(error.message);
      } finally {
        setBusy(false);
      }
    },
    targets: nodes.filter((n) => current && !current.ids.includes(n.id)),
    hover,
    drag,
    drop,
    members,
    layout,
    selected,
    copy,
    flush,
    membership,
    motion,
    previewMove: (g, dx, dy, end) =>
      setMotion(end ? null : { ids: new Set(g.ids), dx, dy }),
    rename: (g) => {
      const name = window.prompt(t("groupName"), g.name)?.trim();
      if (name) patch(g, { name: name.slice(0, 100) });
    },
  };
}
