import { useLanguage } from "../i18n/LanguageContext";
import React, { useState, useRef } from "react";
import { ViewportPortal } from "@xyflow/react";
import { bounds, grid, resize } from "../utils/canvasGroups";
import "./CanvasGroups.css";

export function GroupFrames({ model: m, zoom, disabled, pan }) {
  const [preview, setPreview] = useState(null);
  const gesture = useRef(null);
  function start(e, g, dir = "") {
    if (disabled || pan || e.button !== 0) return;
    e.stopPropagation();
    m.select(g.id);
    if (g.locked) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    gesture.current = {
      x: e.clientX,
      y: e.clientY,
      g,
      dir,
      min: bounds(m.members(g), 16),
    };
  }
  function move(e) {
    const d = gesture.current;
    if (!d) return;
    const dx = (e.clientX - d.x) / zoom,
      dy = (e.clientY - d.y) / zoom;
    if (!d.dir && Math.hypot(dx, dy) * zoom < 3) return;
    const g = d.g;
    const next = d.dir
      ? resize(g, d.dir, dx, dy, d.min)
      : { ...g, x: g.x + dx, y: g.y + dy };
    d.next = next;
    setPreview(next);
    if (!d.dir) m.previewMove(g, dx, dy);
  }
  function finish(cancel) {
    const d = gesture.current;
    gesture.current = null;
    setPreview(null);
    if (!d?.next) return;
    if (!d.dir) m.previewMove(d.g, 0, 0, true);
    if (cancel) return;
    m.setActive(d.g.id);
    const next = m.groups.map((g) => (g.id === d.g.id ? d.next : g));
    if (d.dir) m.save(next);
    else {
      const positions = {};
      for (const n of m.members(d.g))
        positions[n.id] = {
          x: n.position.x + d.next.x - d.g.x,
          y: n.position.y + d.next.y - d.g.y,
        };
      m.layout(next, positions);
    }
  }
  return (
    <ViewportPortal>
      {m.groups.map((item) => {
        const g = preview?.id === item.id ? preview : item;
        const chosen = g.id === m.active;
        const ready = Object.values(m.hover).includes(g.id);
        return (
          <div
            key={g.id}
            className={
              "cg-frame nopan nodrag " +
              (chosen ? "chosen " : "") +
              (ready ? "ready " : "") +
              (g.collapsed ? "folded" : "")
            }
            style={{
              left: g.x,
              top: g.y,
              width: g.collapsed ? 230 : g.w,
              height: g.collapsed ? 54 : g.h,
              "--cg-color": g.color,
              "--scale": 1 / zoom,
              pointerEvents: pan ? "none" : "auto",
            }}
            onMouseDown={(e) => e.stopPropagation()}
            onPointerDown={(e) => start(e, item)}
            onPointerMove={move}
            onPointerUp={() => finish(false)}
            onPointerCancel={() => finish(true)}
            onDoubleClick={() => {
              if (!disabled && !g.locked) m.rename(item);
            }}
          >
            <div className="cg-title" title={g.name}>
              {g.locked ? "🔒 " : ""}
              {g.collapsed ? "▸ " : ""}
              {g.name} · {g.ids.length}
            </div>
            {chosen &&
              !disabled &&
              !g.locked &&
              !g.collapsed &&
              ["n", "ne", "e", "se", "s", "sw", "w", "nw"].map((dir) => (
                <i
                  key={dir}
                  onPointerDown={(e) => start(e, item, dir)}
                  style={{
                    left: dir.includes("w")
                      ? 0
                      : dir.includes("e")
                        ? "100%"
                        : "50%",
                    top: dir.includes("n")
                      ? 0
                      : dir.includes("s")
                        ? "100%"
                        : "50%",
                    cursor: dir + "-resize",
                  }}
                />
              ))}
          </div>
        );
      })}
    </ViewportPortal>
  );
}

export function GroupTools({ model: m, viewport: v, download, models, edges }) {
  const { t } = useLanguage();
  const [connecting, setConnecting] = useState(false);
  const [order, setOrder] = useState(null);
  const from = useRef(0);
  const g = m.current;
  const count = g
    ? m
        .members(g)
        .filter(
          (n) =>
            n.data.node.currentAssetId &&
            n.data.node.asset?.storageProvider !== "volcengine",
        ).length
    : 0;
  const anchor = g || (m.selected.length > 1 ? bounds(m.selected) : null);
  const x = anchor
    ? v.x + (anchor.x + (g?.collapsed ? 115 : anchor.w / 2)) * v.zoom
    : 0;
  const y = anchor ? v.y + anchor.y * v.zoom : 0;
  function reorder(a, b) {
    if (b < 0 || b >= order.length) return;
    const next = order.slice();
    next.splice(b, 0, ...next.splice(a, 1));
    setOrder(next);
  }
  const dismiss = () => setOrder(null);
  return (
    <>
      {anchor && !m.busy && (
        <div
          className="cg-tools"
          style={{
            "--center": x + "px",
            top: "clamp(10px," + (y - 80) + "px,100% - 58px)",
          }}
          onPointerDown={(e) => e.stopPropagation()}
        >
          {!g ? (
            <button onClick={m.create}>
              ⊞　{t("groupName")}　
              {navigator.platform.includes("Mac") ? "⌘" : "Ctrl+"}G
            </button>
          ) : (
            <>
              <button
                disabled={!m.targets.length}
                onClick={() => setConnecting(true)}
              >
                {t("groupConnect")}
              </button>
              <button disabled={!count} onClick={() => download(g)}>
                ↓ {t("download")} ({count})
              </button>
              <button disabled={g.locked} onClick={() => setOrder(g.ids)}>
                {t("groupSort")}
              </button>
              <button
                disabled={g.locked || g.collapsed}
                onClick={() => m.layout(m.groups, grid(g, m.members(g)))}
              >
                {t("groupGrid")}
              </button>
              <button onClick={() => m.copy(g)}>{t("copy")}</button>
              <button onClick={() => m.patch(g, { collapsed: !g.collapsed })}>
                {t(g.collapsed ? "groupExpand" : "groupFold")}
              </button>
              <button onClick={() => m.patch(g, { locked: !g.locked })}>
                {t(g.locked ? "groupUnlock" : "groupLock")}
              </button>
              <button disabled={g.locked} onClick={() => m.rename(g)}>
                {t("rename")}
              </button>
              <input
                type="color"
                title={t("groupColor")}
                disabled={g.locked}
                value={g.color}
                onChange={(e) => m.patch(g, { color: e.target.value })}
              />
              <button disabled={g.locked} onClick={m.split}>
                {t("groupSplit")}
              </button>
            </>
          )}
        </div>
      )}
      {Object.values(m.hover).some(Boolean) && (
        <div className="cg-hint">
          {t(
            Object.values(m.hover).some((id) => id && id !== "out")
              ? "groupJoin"
              : "groupOut",
          )}
        </div>
      )}
      {connecting && g && (
        <GroupConnect
          model={m}
          edges={edges}
          models={models}
          close={() => setConnecting(false)}
        />
      )}
      {order && g && (
        <div
          className="cg-mask"
          onClick={dismiss}
          onKeyDown={(e) => {
            e.stopPropagation();
            if (e.key === "Escape") dismiss();
          }}
        >
          <section role="dialog" onClick={(e) => e.stopPropagation()}>
            <h3>{t("groupSort")}</h3>
            <p>{t("groupOrderHint")}</p>
            <div className="cg-list">
              {order.map((id, i) => {
                const n = m.members(g).find((n) => n.id === id);
                return (
                  <div
                    key={id}
                    draggable
                    onDragStart={() => {
                      from.current = i;
                    }}
                    onDragOver={(e) => e.preventDefault()}
                    onDrop={() => reorder(from.current, i)}
                  >
                    <span>
                      ⠿　{i + 1}　{n?.data.node.title || id}
                    </span>
                    <button onClick={() => reorder(i, i - 1)}>↑</button>
                    <button onClick={() => reorder(i, i + 1)}>↓</button>
                  </div>
                );
              })}
            </div>
            <button autoFocus onClick={dismiss}>
              {t("groupCancel")}
            </button>
            <button
              onClick={() => {
                m.patch(g, { ids: order });
                dismiss();
              }}
            >
              {t("groupApply")}
            </button>
          </section>
        </div>
      )}
    </>
  );
}

function GroupConnect({ model: m, edges, models, close }) {
  const { t } = useLanguage();
  const [target, setTarget] = useState(null);
  const [picked, setPicked] = useState([]);
  const targetNode = m.targets.find((n) => n.id === target)?.data.node;
  const provider = models.find(
    (model) => model.key === targetNode?.modelKey,
  )?.provider;
  const existing = new Set(
    edges.filter((e) => e.target === target).map((e) => e.source),
  );
  const sources = m.members(m.current).map(({ id, data: { node } }) => {
    const kind = node.nodeType;
    const noMedia =
      targetNode?.nodeType === "text" ||
      (provider === "poyo" && targetNode?.nodeType === "audio");
    const unsupported =
      kind !== "text" &&
      (noMedia ||
        (provider === "aliyun" &&
          (kind === "video" ||
            (targetNode?.nodeType === "image" && kind !== "image"))));
    const empty =
      kind === "text" ? !node.content?.trim() : !node.currentAssetId;
    return {
      id,
      node,
      reason: existing.has(id)
        ? "groupExisting"
        : empty
          ? "groupMissing"
          : unsupported
            ? "groupUnsupported"
            : "",
    };
  });
  const ids = sources
    .filter((s) => !s.reason && picked.includes(s.id))
    .map((s) => s.id);
  return (
    <div
      className="cg-mask"
      onClick={close}
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === "Escape") close();
      }}
    >
      <section role="dialog" onClick={(e) => e.stopPropagation()}>
        <h3>{t(target ? "groupSources" : "groupChoose")}</h3>
        <div className="cg-list">
          {!target
            ? m.targets.map(({ id, data: { node } }) => (
                <div key={id}>
                  <button onClick={() => setTarget(id)}>
                    {node.title} · {t(node.nodeType)} #{id}
                  </button>
                </div>
              ))
            : sources.map(({ id, node, reason }) => (
                <label key={id}>
                  <input
                    type="checkbox"
                    disabled={!!reason}
                    checked={picked.includes(id)}
                    onChange={(e) =>
                      setPicked(
                        e.target.checked
                          ? [...picked, id]
                          : picked.filter((key) => key !== id),
                      )
                    }
                  />
                  {node.title} #{id} · {t(reason || node.nodeType)}
                </label>
              ))}
        </div>
        <button autoFocus onClick={close}>
          {t("groupCancel")}
        </button>
        {target && (
          <button
            disabled={!ids.length || ids.length > 50}
            onClick={() => {
              m.connect(target, ids);
              close();
            }}
          >
            {t("groupConnect")} ({ids.length})
          </button>
        )}
      </section>
    </div>
  );
}
