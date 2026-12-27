export function applyGroupPositions(nodes, positions) {
  return nodes.map((item) => {
    const position = positions[item.id];
    if (!position) return item;
    const node = { ...item.data.node, posX: position.x, posY: position.y };
    return {
      ...item,
      dragging: false,
      position,
      data: { ...item.data, node },
    };
  });
}

export const groupId = () =>
  globalThis.crypto?.randomUUID?.() ||
  "g-" + Date.now() + "-" + Math.random().toString(36).slice(2);
export const dimensions = (n) => ({
  w: Number(n.measured?.width || n.width || n.style?.width) || 180,
  h: Number(n.measured?.height || n.height || n.style?.height) || 120,
});
export function bounds(items, pad = 32) {
  const x = Math.min(...items.map((n) => n.position.x)) - pad;
  const y = Math.min(...items.map((n) => n.position.y)) - pad - 24;
  return {
    x,
    y,
    w: Math.max(...items.map((n) => n.position.x + dimensions(n).w)) + pad - x,
    h: Math.max(...items.map((n) => n.position.y + dimensions(n).h)) + pad - y,
  };
}
export function resize(g, direction, dx, dy, min) {
  const x = direction.includes("w") ? Math.min(g.x + dx, min.x) : g.x;
  const y = direction.includes("n") ? Math.min(g.y + dy, min.y) : g.y;
  const right = g.x + g.w + (direction.includes("e") ? dx : 0);
  const bottom = g.y + g.h + (direction.includes("s") ? dy : 0);
  return {
    ...g,
    x,
    y,
    w: Math.max(right, min.x + min.w) - x,
    h: Math.max(bottom, min.y + min.h) - y,
  };
}
export function cleanGroups(groups, nodes) {
  const ids = new Set(nodes.map((n) => n.id));
  return groups
    .map((g) => ({ ...g, ids: g.ids.filter((id) => ids.has(id)) }))
    .filter((g) => g.ids.length);
}
export function dropTarget(groups, n) {
  const { w, h } = dimensions(n);
  const x = n.position.x + w / 2,
    y = n.position.y + h / 2;
  const inside = (g) =>
    !g.locked &&
    !g.collapsed &&
    x >= g.x &&
    x <= g.x + g.w &&
    y >= g.y &&
    y <= g.y + g.h;
  return (
    groups.find((g) => g.ids.includes(n.id) && (g.locked || inside(g))) ||
    groups.slice().reverse().find(inside)
  );
}
export function dropMembers(groups, items, ready) {
  return groups
    .map((g) => {
      if (g.locked || g.collapsed) return g;
      let next = { ...g, ids: [...g.ids] };
      for (const n of items) {
        const target = dropTarget(groups, n);
        const member = g.ids.includes(n.id);
        if (member && target !== g)
          next.ids = next.ids.filter((id) => id !== n.id);
        if (target !== g || (!member && ready[n.id] !== g.id)) continue;
        if (!member) next.ids.push(n.id);
        next = resize(next, "nw", 0, 0, bounds([n], 16));
      }
      return next;
    })
    .filter((g) => g.ids.length);
}
export function grid(g, items) {
  let x = 32,
    y = 56,
    row = 0;
  const positions = {};
  for (const item of items) {
    const { w, h } = dimensions(item);
    if (x > 32 && x + w + 32 > g.w) {
      x = 32;
      y += row + 64;
      row = 0;
    }
    positions[item.id] = { x: g.x + x, y: g.y + y };
    row = Math.max(row, h);
    x += w + 40;
  }
  return positions;
}
