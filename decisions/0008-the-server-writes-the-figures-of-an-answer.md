---
status: accepted
date: 2026-12-26
---

# The server writes the figures of an answer

## Context

A model answers questions about the data of a person with a sentence. It can misread, miscalculate or invent a figure, and a purpose is text from a stranger that can try to steer it. A figure in that sentence looks as true as one of the statistics.

## Options

- The sentence holds no figure at all, and the figures stand only in tables below it.
- The model writes figures, and the server compares each number with the results afterwards.
- The model names a value of a result, and the server puts the value in.

## Decision

Every value of a result has an id. The model writes the id where the value belongs, and the server fills it in. A text with a figure of its own is not shown.

## Consequences

- No digit, currency sign, percent sign or word for a large number of the model reaches a person.
- A weak model shows only tables more often.
- Small numbers written as words are not recognized, and a value can stand in a wrong sentence. So the tables are shown with every answer.
- Every later query has to name its values.
