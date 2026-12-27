import { useState } from "react";

/** Owns account dialog inputs and clears secrets when the dialog closes. */
export const useAccountFormFields = (onClose: () => void) => {
  const [name, setName] = useState("");
  const [fullName, setFullName] = useState("");
  const [preset, setPreset] = useState<"user" | "admin" | "security">("user");
  const [password, setPasswordValue] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [selectedGroups, setSelectedGroups] = useState<string[] | null>(null);
  const [feedback, setFeedback] = useState("");
  const close = () => {
    setName("");
    setFullName("");
    setPreset("user");
    setPasswordValue("");
    setConfirmation("");
    setSelectedGroups(null);
    setFeedback("");
    onClose();
  };
  return {
    name,
    setName,
    fullName,
    setFullName,
    preset,
    setPreset,
    password,
    setPasswordValue,
    confirmation,
    setConfirmation,
    selectedGroups,
    setSelectedGroups,
    feedback,
    setFeedback,
    close,
  };
};
