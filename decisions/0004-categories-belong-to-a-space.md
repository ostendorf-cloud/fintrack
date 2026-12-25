---
status: accepted
date: 2026-12-25
---

# Categories and rules belong to a space

## Context

A transaction needs one category. A household sorts its accounts together and a person sorts their private ones. An account moves between the two, and statistics later add both up for one person.

## Options

- Each space has its own editable copy of the starting set and its own rules.
- One set for the household, shared with every member's personal space: a move needs no mapping, but a member cannot change a category without changing it for all.
- Fixed main categories with free subcategories: statistics add up without a merge, but nobody can rename or drop a main category.

## Decision

Each space has its own copy and its own rules. A category of the starting set carries a stable `key`, also after a rename.

## Consequences

- A move of an account maps each manual value into the target space: the same `key`, else the same kind, parent and name, else a new copy.
- Automatic values are sorted again with the rules of the target.
- Statistics of a person merge the two spaces by `key` and show categories without one separately.
- A change to the starting set needs a migration that adds it to every space.
