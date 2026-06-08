-- Drop legacy AI/agent tables after agent reset.
-- The new agent implementation will start from ai_sessions, ai_messages,
-- and provider settings only; proposal/state tables will be redesigned if needed.

DROP TABLE IF EXISTS agent_action_plan_batches;
DROP TABLE IF EXISTS agent_action_plans;
DROP TABLE IF EXISTS agent_proposals;
DROP TABLE IF EXISTS agent_session_memory;
DROP TABLE IF EXISTS ai_pending_actions;
DROP TABLE IF EXISTS ai_task_states;
DROP TABLE IF EXISTS ai_user_facts;
DROP TABLE IF EXISTS exam_ai_context_indexes;
