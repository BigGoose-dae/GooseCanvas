import { test } from "node:test";
import assert from "node:assert/strict";
import {
  applyGroupPositions,
  bounds,
  resize,
  grid,
  dropTarget,
  dropMembers,
  cleanGroups,
} from "../utils/canvasGroups.js";

const node = (id, x, y = 80) => ({
  id,
  position: { x, y },
  width: 80,
  height: 50,
});
const a = node("1", 20),
  b = node("2", 150),
  c = node("3", 400);
const g = { id: "a", ids: ["2", "1"], ...bounds([a, b]) };

test("group drops finish every moved node without reverting selection or edits", () => {
  const items = [a, b, c].map((item) => ({
    ...item,
    dragging: item !== c,
    selected: item === b,
    data: { node: { content: "latest" }, editing: false },
  }));
  const positions = { 1: { x: 0, y: 10 }, 2: { x: 130, y: 0 } };
  const next = applyGroupPositions(items, positions);
  assert.deepEqual(next.map((n) => n.dragging), [false, false, false]);
  assert.deepEqual(next.map((n) => n.selected), [false, true, false]);
  assert.deepEqual(next[0].data.node, { content: "latest", posX: 0, posY: 10 });
  assert.deepEqual(next[1].position, positions[2]);
  assert.equal(next[2], items[2]);
  assert.equal(items[0].dragging, true);
});

test("resizing over an independent node never enrolls it without a deliberate drop", () => {
  const expanded = resize(g, "se", 400, 300, bounds([a, b], 16));
  assert.deepEqual(expanded.ids, ["2", "1"]);
  assert.deepEqual(dropMembers([expanded], [c], {})[0].ids, ["2", "1"]);
  const result = dropMembers([expanded], [c], { 3: "a" });
  assert.deepEqual(result[0].ids, ["2", "1", "3"]);
  assert.deepEqual(dropMembers(result, [node("3", 900)], {})[0].ids, [
    "2",
    "1",
  ]);
  assert.deepEqual(cleanGroups(result, [b])[0].ids, ["2"]);
  assert.deepEqual(cleanGroups(result, []), []);
});

test("locked or folded groups reject drops, transfers preserve unique membership", () => {
  const other = { id: "b", ids: ["3"], ...bounds([c]) };
  const moved = node("1", 410);
  assert.equal(dropTarget([{ ...other, locked: true }], moved), undefined);
  assert.equal(dropTarget([{ ...other, collapsed: true }], moved), undefined);
  const result = dropMembers([g, other], [moved], { 1: "b" });
  assert.deepEqual(
    result.map((x) => x.ids),
    [["2"], ["3", "1"]],
  );
  assert.deepEqual(g.ids, ["2", "1"]);
});

test("minimum dimensions protect members and manual grid uses stored order", () => {
  const min = bounds([a, b], 16);
  assert.equal(resize(g, "nw", 999, 999, min).x, min.x);
  const pos = grid(g, [b, a]);
  assert.ok(pos["2"].x < pos["1"].x);
  assert.equal(a.position.x, 20);
});
