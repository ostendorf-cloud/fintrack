-- SPDX-License-Identifier: Elastic-2.0

-- The questions of a person to their own data.

-- name: InsertConversation :exec
INSERT INTO conversations (id, user_id) VALUES (@id, @user_id);

-- name: ListConversations :many
-- Newest first. The title is the first question.
SELECT c.id, (c.household_id IS NOT NULL)::boolean AS has_household_data, c.created_at, c.updated_at,
       COALESCE((SELECT q.question FROM conversation_questions q
                 WHERE q.user_id = c.user_id AND q.conversation_id = c.id ORDER BY q.id LIMIT 1), '')::text AS title
FROM conversations c
WHERE c.user_id = @user_id AND (sqlc.narg('before')::uuid IS NULL OR c.id < sqlc.narg('before'))
ORDER BY c.id DESC
LIMIT @max_rows;

-- name: GetConversation :one
SELECT id, household_id, created_at, updated_at FROM conversations WHERE id = @id AND user_id = @user_id;

-- name: DeleteConversation :execrows
DELETE FROM conversations WHERE id = @id AND user_id = @user_id;

-- name: CountConversations :one
SELECT count(*) FROM conversations WHERE user_id = @user_id;

-- name: InsertQuestion :exec
INSERT INTO conversation_questions (id, user_id, conversation_id, question, state, running_until, created_at)
VALUES (@id, @user_id, @conversation_id, @question, 'running', sqlc.arg(running_until)::timestamptz, sqlc.arg(created_at)::timestamptz);

-- name: ListQuestions :many
-- The questions of a conversation, oldest first.
SELECT id, conversation_id, question, state, COALESCE(error_code, '')::text AS error_code, running_until, answer, queries, created_at
FROM conversation_questions
WHERE user_id = @user_id AND conversation_id = @conversation_id
ORDER BY id
LIMIT 100;

-- name: ListQuestionsOfPerson :many
-- Every question of a person for the export, those of one conversation together, oldest first.
SELECT id, conversation_id, question, state, COALESCE(error_code, '')::text AS error_code, running_until, answer, queries, created_at
FROM conversation_questions
WHERE user_id = @user_id
ORDER BY conversation_id, id
LIMIT 20000;

-- name: ExpireQuestions :exec
-- A run that no process finishes any more.
UPDATE conversation_questions
SET state = 'failed', error_code = 'interrupted', running_until = NULL, updated_at = now()
WHERE user_id = @user_id AND state = 'running' AND running_until <= sqlc.arg(now)::timestamptz;

-- name: QuestionRuns :one
-- False when the question was deleted or given up: its run then stops.
SELECT EXISTS (SELECT FROM conversation_questions WHERE id = @id AND user_id = @user_id AND state = 'running');

-- name: FinishQuestion :execrows
-- No row means that the question was deleted or given up meanwhile.
UPDATE conversation_questions
SET state = @state, error_code = sqlc.narg('error_code'), running_until = NULL, answer = sqlc.narg('answer'),
    queries = @queries, updated_at = now()
WHERE id = @id AND user_id = @user_id AND state = 'running';

-- name: TouchConversation :exec
UPDATE conversations SET updated_at = now() WHERE id = @id AND user_id = @user_id;

-- name: SetConversationHousehold :exec
UPDATE conversations SET household_id = sqlc.arg(household_id)::uuid WHERE id = @id AND user_id = @user_id;

-- name: DeleteConversationsOfUser :exec
DELETE FROM conversations WHERE user_id = @user_id;

-- name: DeleteConversationsOfHousehold :exec
DELETE FROM conversations WHERE user_id = @user_id AND household_id = sqlc.arg(household_id)::uuid;
