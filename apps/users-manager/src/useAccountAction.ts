import { useLanguage } from "@lite-nas/language";
import { type FormEvent, useState } from "react";
import type { AccountAction } from "./AccountsActionDialog";
import { useAccounts } from "./accounts-context";
import { accountCreateSchema, accountPasswordSchema } from "./schemas";
import { useAccountFormFields } from "./useAccountFormFields";

type Fields = ReturnType<typeof useAccountFormFields>;

/** Validates dialog fields before a host account mutation is sent. */
const validate = (
  action: AccountAction,
  fields: Fields,
): "passwordMismatch" | "invalidInput" | null => {
  if (
    action.kind !== "groups" &&
    (fields.password !== fields.confirmation ||
      !accountPasswordSchema.safeParse({ password: fields.password }).success)
  )
    return "passwordMismatch";
  if (
    action.kind === "create" &&
    !accountCreateSchema.safeParse({
      name: fields.name,
      full_name: fields.fullName,
      preset: fields.preset,
      password: fields.password,
    }).success
  )
    return "invalidInput";
  return null;
};

/** Sends the validated mutation through the account provider. */
export const useAccountAction = (
  action: AccountAction | null,
  onClose: () => void,
  onError: () => void,
) => {
  const { getLabel } = useLanguage();
  const api = useAccounts();
  const fields = useAccountFormFields(onClose);
  const [busy, setBusy] = useState(false);
  const perform = async (selected: AccountAction) => {
    setBusy(true);
    try {
      await execute(selected, fields, api);
      fields.close();
    } catch {
      fields.setFeedback(getLabel("accounts.actionFailed"));
      onError();
      await api.refresh();
    } finally {
      setBusy(false);
    }
  };
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!action || busy) return;
    const invalid = validate(action, fields);
    if (invalid) {
      fields.setFeedback(getLabel(`accounts.${invalid}`));
      return;
    }
    await perform(action);
  };
  return { ...fields, busy, submit };
};

/** Dispatches one valid account action to its matching API method. */
const execute = (
  action: AccountAction,
  fields: Fields,
  api: ReturnType<typeof useAccounts>,
): Promise<void> => {
  if (action.kind === "create")
    return api.create({
      name: fields.name,
      full_name: fields.fullName,
      preset: fields.preset,
      password: fields.password,
    });
  if (action.kind === "password") return api.setPassword(action.user.name, fields.password);
  return api.replaceGroups(
    action.user.name,
    fields.selectedGroups ??
      action.user.groups.filter((group) => group !== action.user.primary_group),
  );
};

/** Form state and mutation callback used by AccountsActionDialog. */
export type AccountForm = ReturnType<typeof useAccountAction>;
