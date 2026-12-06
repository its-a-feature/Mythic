-- +migrate Up
LOCK TABLE public.buildparameter, public.buildparameterinstance, public.browserscript, public.attackcommand
    IN SHARE ROW EXCLUSIVE MODE;

-- Prefer an active definition, then the lowest ID.
CREATE TEMP TABLE duplicate_buildparameters ON COMMIT DROP AS
SELECT id AS duplicate_id, canonical_id
FROM (
    SELECT id, first_value(id) OVER (
        PARTITION BY payload_type_id, name
        ORDER BY deleted, id
    ) AS canonical_id
    FROM public.buildparameter
) AS definitions
WHERE id <> canonical_id;

-- Move the foreign keys before deleting definitions so the cascade preserves every instance.
UPDATE public.buildparameterinstance AS instance
SET build_parameter_id = duplicate.canonical_id
FROM duplicate_buildparameters AS duplicate
WHERE instance.build_parameter_id = duplicate.duplicate_id;

DELETE FROM public.buildparameter AS parameter
USING duplicate_buildparameters AS duplicate
WHERE parameter.id = duplicate.duplicate_id;

ALTER TABLE public.buildparameter DROP CONSTRAINT IF EXISTS buildparameter_payload_type_id_name_key;
ALTER TABLE public.buildparameter ADD CONSTRAINT buildparameter_payload_type_id_name_key
    UNIQUE (payload_type_id, name);

-- The original index already prevents duplicate operator copies. Keep the
-- lowest ID for each base script, separately for each UI.
DELETE FROM public.browserscript AS script
USING (
    SELECT id, row_number() OVER (PARTITION BY command_id, for_new_ui ORDER BY id) AS position
    FROM public.browserscript
    WHERE operator_id IS NULL
) AS ranked
WHERE script.id = ranked.id AND ranked.position > 1;

DROP INDEX IF EXISTS public.browserscript_command_id_operator_id_for_new_ui;
CREATE UNIQUE INDEX browserscript_command_id_operator_id_for_new_ui
    ON public.browserscript (command_id, operator_id, for_new_ui) NULLS NOT DISTINCT;

DELETE FROM public.attackcommand AS mapping
USING (
    SELECT id, row_number() OVER (PARTITION BY command_id, attack_id ORDER BY id) AS position
    FROM public.attackcommand
) AS ranked
WHERE mapping.id = ranked.id AND ranked.position > 1;

ALTER TABLE public.attackcommand DROP CONSTRAINT IF EXISTS attackcommand_command_id_attack_id_key;
ALTER TABLE public.attackcommand ADD CONSTRAINT attackcommand_command_id_attack_id_key
    UNIQUE (command_id, attack_id);

ALTER TABLE public.operation ADD COLUMN IF NOT EXISTS uuid text DEFAULT gen_random_uuid() NOT NULL;

LOCK TABLE public.payload_build_step IN SHARE ROW EXCLUSIVE MODE;

DELETE FROM public.payload_build_step AS step
USING (
    SELECT id, row_number() OVER (PARTITION BY payloadtype_id, step_number ORDER BY id) AS position
    FROM public.payload_build_step
    WHERE payload_id IS NULL AND payloadtype_id IS NOT NULL
) AS ranked
WHERE step.id = ranked.id AND ranked.position > 1;

DROP INDEX IF EXISTS public.payload_build_step_template_position_key;
CREATE UNIQUE INDEX payload_build_step_template_position_key
    ON public.payload_build_step (payloadtype_id, step_number)
    WHERE payload_id IS NULL AND payloadtype_id IS NOT NULL;

-- +migrate Down
-- Consolidated rows and instance links stay as migrated.
DROP INDEX IF EXISTS public.payload_build_step_template_position_key;
ALTER TABLE public.attackcommand DROP CONSTRAINT IF EXISTS attackcommand_command_id_attack_id_key;
DROP INDEX IF EXISTS public.browserscript_command_id_operator_id_for_new_ui;
CREATE UNIQUE INDEX browserscript_command_id_operator_id_for_new_ui
    ON public.browserscript (command_id, operator_id, for_new_ui);
ALTER TABLE public.buildparameter DROP CONSTRAINT IF EXISTS buildparameter_payload_type_id_name_key;
ALTER TABLE public.operation DROP IF EXISTS uuid;
