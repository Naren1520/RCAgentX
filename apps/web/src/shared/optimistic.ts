/**
 * Optimistic updates: show the result of an action at once, send it, and put
 * things back exactly as they were if it turns out not to have worked.
 */

export type Outcome<T> = { ok: true; value: T } | { ok: false; error: unknown };

/**
 * Runs one optimistic action. `apply` shows the result straight away, `run`
 * does the real work, and `rollback` undoes `apply` (and reports the error)
 * if the work fails. It never throws for a failed `run`: the outcome says
 * what happened.
 */
export async function optimistic<T>(steps: {
  apply: () => void;
  run: () => Promise<T>;
  rollback: (error: unknown) => void;
}): Promise<Outcome<T>> {
  steps.apply();
  try {
    return { ok: true, value: await steps.run() };
  } catch (error) {
    steps.rollback(error);
    return { ok: false, error };
  }
}

/** An item taken out of a list, and the way to put it back. */
export type Removal<T> = {
  item: T;
  /** The list without the item. */
  next: T[];
  /**
   * The given list with the item back where it was. The list may have changed
   * since: the item goes after the nearest item that used to be before it and
   * is still there, or first if none is. If it is already there, nothing changes.
   */
  restore: (current: readonly T[]) => T[];
};

/** Takes the item with this key out of a list. Undefined if it is not there. */
export function takeOut<T>(list: readonly T[], keyOf: (item: T) => string, key: string): Removal<T> | undefined {
  const index = list.findIndex((item) => keyOf(item) === key);
  if (index < 0) return undefined;
  const item = list[index];
  const before = list.slice(0, index).map(keyOf);
  return {
    item,
    next: list.filter((_, i) => i !== index),
    restore(current) {
      if (current.some((other) => keyOf(other) === key)) return [...current];
      let at = 0;
      for (let i = before.length - 1; i >= 0; i--) {
        const found = current.findIndex((other) => keyOf(other) === before[i]);
        if (found >= 0) {
          at = found + 1;
          break;
        }
      }
      return [...current.slice(0, at), item, ...current.slice(at)];
    },
  };
}
