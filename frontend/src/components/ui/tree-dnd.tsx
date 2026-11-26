"use client";

/**
 * TreeDnd — two-level drag-and-drop: containers (sections/modules) and items
 * (steps/lessons) with cross-container moves. The lean sibling of the exam
 * canvas DnD: pages own the row markup, this file owns sensors, collision,
 * move logic and the sortable wrappers. Dnd ids are namespaced "c:<id>" and
 * "i:<id>"; commit hands back the full {id, itemIds} tree for the existing
 * one-shot reorder APIs.
 */

import {
  DndContext,
  PointerSensor,
  closestCorners,
  useSensor,
  useSensors,
  type DragEndEvent,
  type DragOverEvent,
} from "@dnd-kit/core";
import { SortableContext, arrayMove, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical } from "lucide-react";
import { cn } from "@/lib/cn";

export interface TreeContainer {
  id: string;
  itemIds: string[];
}

function findContainer(tree: TreeContainer[], dndId: string): string | null {
  if (dndId.startsWith("c:")) return dndId.slice(2);
  const raw = dndId.slice(2);
  for (const c of tree) if (c.itemIds.includes(raw)) return c.id;
  return null;
}

export function TreeDnd({
  tree,
  onTreeChange,
  onCommit,
  children,
}: {
  tree: TreeContainer[];
  onTreeChange: (t: TreeContainer[]) => void;
  onCommit: (t: TreeContainer[]) => void;
  children: React.ReactNode;
}) {
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 5 } }));

  // Cross-container moves happen live during dragOver so the row visually
  // leaves its old section; same-container ordering settles on dragEnd.
  function handleDragOver(e: DragOverEvent) {
    const { active, over } = e;
    if (!over) return;
    const activeId = String(active.id);
    const overId = String(over.id);
    if (!activeId.startsWith("i:")) return;
    const from = findContainer(tree, activeId);
    const to = findContainer(tree, overId);
    if (!from || !to || from === to) return;
    const raw = activeId.slice(2);
    const next = tree.map((c) => ({ ...c, itemIds: [...c.itemIds] }));
    const src = next.find((c) => c.id === from)!;
    const dst = next.find((c) => c.id === to)!;
    src.itemIds = src.itemIds.filter((x) => x !== raw);
    const overIndex = overId.startsWith("i:") ? dst.itemIds.indexOf(overId.slice(2)) : dst.itemIds.length;
    dst.itemIds.splice(overIndex < 0 ? dst.itemIds.length : overIndex, 0, raw);
    onTreeChange(next);
  }

  function handleDragEnd(e: DragEndEvent) {
    const { active, over } = e;
    if (!over) {
      onCommit(tree);
      return;
    }
    const activeId = String(active.id);
    const overId = String(over.id);
    let next = tree;
    if (activeId.startsWith("c:") && overId.startsWith("c:") && activeId !== overId) {
      const oldIndex = tree.findIndex((c) => `c:${c.id}` === activeId);
      const newIndex = tree.findIndex((c) => `c:${c.id}` === overId);
      if (oldIndex >= 0 && newIndex >= 0) next = arrayMove(tree, oldIndex, newIndex);
    } else if (activeId.startsWith("i:") && overId.startsWith("i:") && activeId !== overId) {
      const from = findContainer(tree, activeId);
      const to = findContainer(tree, overId);
      if (from && to && from === to) {
        next = tree.map((c) => {
          if (c.id !== from) return c;
          return { ...c, itemIds: arrayMove(c.itemIds, c.itemIds.indexOf(activeId.slice(2)), c.itemIds.indexOf(overId.slice(2))) };
        });
      }
    }
    if (next !== tree) onTreeChange(next);
    onCommit(next);
  }

  return (
    <DndContext sensors={sensors} collisionDetection={closestCorners} onDragOver={handleDragOver} onDragEnd={handleDragEnd}>
      <SortableContext items={tree.map((c) => `c:${c.id}`)} strategy={verticalListSortingStrategy}>
        {children}
      </SortableContext>
    </DndContext>
  );
}

/** Nested sortable scope for one container's items. */
export function SortableItems({ itemIds, children }: { itemIds: string[]; children: React.ReactNode }) {
  return (
    <SortableContext items={itemIds.map((i) => `i:${i}`)} strategy={verticalListSortingStrategy}>
      {children}
    </SortableContext>
  );
}

/**
 * SortableNode — wraps one row; renders children with the drag handle so the
 * page decides where the grip sits. Handle-only activation keeps row clicks
 * (expand, buttons) working normally.
 */
export function SortableNode({
  id,
  disabled,
  className,
  children,
}: {
  id: string;
  disabled?: boolean;
  className?: string;
  children: (handle: React.ReactNode) => React.ReactNode;
}) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id, disabled });
  const handle = disabled ? null : (
    <button
      type="button"
      title="Seret untuk memindahkan"
      {...attributes}
      {...listeners}
      className="cursor-grab touch-none rounded p-1 text-[var(--muted-foreground)] hover:bg-[var(--muted)] active:cursor-grabbing"
    >
      <GripVertical size={13} />
    </button>
  );
  return (
    <div ref={setNodeRef} style={{ transform: CSS.Translate.toString(transform), transition }} className={cn(isDragging && "relative z-10 opacity-70", className)}>
      {children(handle)}
    </div>
  );
}
