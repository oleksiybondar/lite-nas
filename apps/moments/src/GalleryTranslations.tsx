import { type Language, useLanguage } from "@lite-nas/language";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import InputAdornment from "@mui/material/InputAdornment";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import type { ReactElement } from "react";
import { useEffect, useState } from "react";
import {
  listUserTags,
  loadGalleryTranslations,
  loadTagTranslations,
  saveGalleryTranslation,
  saveTagTranslation,
} from "./moments-data";
import type { TagTranslations, GalleryTranslations as TranslationData } from "./schemas";

const languages: Language[] = ["en", "uk", "da"];
/** Mirrors the flags in the shared language selector for editable target text. */
const languageFlags: Record<Language, string> = { en: "🇬🇧", uk: "🇺🇦", da: "🇩🇰" };
type TranslationEntry = { origin: "MODEL" | "MANUAL"; needsReview: boolean };
type TagEntry = { id: string; data: TagTranslations };

/** Describes the provenance or review state beside an editable translation. */
function translationStateLabel(getLabel: (key: string) => string, item?: TranslationEntry): string {
  if (!item) return "";
  if (item.needsReview) return getLabel("moments.translation.needsReview");
  if (item.origin === "MANUAL") return getLabel("moments.translation.manual");
  return getLabel("moments.translation.model");
}

/** Builds the single field payload accepted by the gallery translation route. */
function galleryTranslationBody(
  field: "name" | "description",
  value: string,
): { name?: string; description?: string } {
  if (field === "name") return { name: value };
  return { description: value };
}

/** Lets an owner inspect and correct saved gallery text in each target language. */
export function GalleryTranslations({
  galleryId,
  open,
}: {
  galleryId: string;
  open: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Stack spacing={1.5} sx={{ borderTop: 1, borderColor: "divider", pt: 2 }}>
      <Typography variant="h6">{getLabel("moments.translation.title")}</Typography>
      <GalleryTextTranslations galleryId={galleryId} open={open} />
      <GalleryTagTranslations galleryId={galleryId} open={open} />
    </Stack>
  );
}

/** Loads the original gallery fields and their saved language variants. */
function GalleryTextTranslations({
  galleryId,
  open,
}: {
  galleryId: string;
  open: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  const [data, setData] = useState<TranslationData | null>(null);
  const [error, setError] = useState(false);
  useEffect(() => {
    if (!open) return;
    setData(null);
    void loadGalleryTranslations(galleryId)
      .then((loaded) => {
        setData(loaded);
        setError(false);
      })
      .catch(() => setError(true));
  }, [galleryId, open]);
  return (
    <>
      {open &&
        data &&
        (["name", "description"] as const).map((field) => (
          <GalleryFieldTranslations
            key={field}
            galleryId={galleryId}
            field={field}
            data={data}
            onSaved={setData}
            onError={setError}
          />
        ))}
      {error && <Alert severity="error">{getLabel("moments.translation.failed")}</Alert>}
    </>
  );
}

/** Edits one gallery field while retaining its authored value. */
function GalleryFieldTranslations({
  galleryId,
  field,
  data,
  onSaved,
  onError,
}: {
  galleryId: string;
  field: "name" | "description";
  data: TranslationData;
  onSaved: (data: TranslationData) => void;
  onError: (error: boolean) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  const [drafts, setDrafts] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      data.translations
        .filter((item) => item.field === field)
        .map((item) => [item.language, item.value]),
    ),
  );
  const [busy, setBusy] = useState(false);
  const sourceLanguage = field === "name" ? data.nameLanguage : data.descriptionLanguage;
  const save = async (language: Language): Promise<void> => {
    setBusy(true);
    try {
      const value = drafts[language] ?? "";
      const body = galleryTranslationBody(field, value);
      onSaved(await saveGalleryTranslation(galleryId, language, body));
      onError(false);
    } catch {
      onError(true);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Stack spacing={1}>
      <Typography variant="subtitle1">{getLabel(`moments.translation.${field}`)}</Typography>
      <Typography variant="body2" color="text.secondary">
        {getLabel("moments.translation.original")} (
        {getLabel(`moments.translation.language.${sourceLanguage || "unknown"}`)}): {data[field]}
      </Typography>
      {languages
        .filter((language) => language !== sourceLanguage)
        .map((language) => (
          <TranslationRow
            key={language}
            language={language}
            value={drafts[language] ?? ""}
            onChange={(value) => setDrafts((current) => ({ ...current, [language]: value }))}
            entry={data.translations.find(
              (item) => item.field === field && item.language === language,
            )}
            busy={busy}
            required={field === "name"}
            multiline={field === "description"}
            onSave={() => save(language)}
          />
        ))}
    </Stack>
  );
}

/** Loads gallery owned tags and their saved language variants. */
function GalleryTagTranslations({
  galleryId,
  open,
}: {
  galleryId: string;
  open: boolean;
}): ReactElement {
  const { getLabel } = useLanguage();
  const [tags, setTags] = useState<TagEntry[]>([]);
  const [error, setError] = useState(false);
  useEffect(() => {
    if (!open) return;
    setTags([]);
    void listUserTags(galleryId)
      .then(async (items) => {
        setTags(
          await Promise.all(
            items.map(async (item) => ({
              id: item.id,
              data: await loadTagTranslations(galleryId, item.id),
            })),
          ),
        );
        setError(false);
      })
      .catch(() => setError(true));
  }, [galleryId, open]);
  return (
    <>
      {open &&
        tags.map((tag) => (
          <TagFieldTranslations
            key={tag.id}
            galleryId={galleryId}
            tag={tag}
            onSaved={(data) =>
              setTags((current) =>
                current.map((item) => (item.id === tag.id ? { ...item, data } : item)),
              )
            }
            onError={setError}
          />
        ))}
      {error && <Alert severity="error">{getLabel("moments.translation.failed")}</Alert>}
    </>
  );
}

/** Edits one user tag in the other supported languages. */
function TagFieldTranslations({
  galleryId,
  tag,
  onSaved,
  onError,
}: {
  galleryId: string;
  tag: TagEntry;
  onSaved: (data: TagTranslations) => void;
  onError: (error: boolean) => void;
}): ReactElement {
  const { getLabel } = useLanguage();
  const [drafts, setDrafts] = useState<Record<string, string>>(() =>
    Object.fromEntries(tag.data.translations.map((item) => [item.language, item.value])),
  );
  const [busy, setBusy] = useState(false);
  const save = async (language: Language): Promise<void> => {
    setBusy(true);
    try {
      await saveTagTranslation(galleryId, tag.id, language, drafts[language] ?? "");
      onSaved(await loadTagTranslations(galleryId, tag.id));
      onError(false);
    } catch {
      onError(true);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Stack spacing={1}>
      <Typography variant="subtitle1">
        {getLabel("moments.translation.tag")}: {tag.data.value}
      </Typography>
      {languages
        .filter((language) => language !== tag.data.sourceLanguage)
        .map((language) => (
          <TranslationRow
            key={language}
            language={language}
            value={drafts[language] ?? ""}
            onChange={(value) => setDrafts((current) => ({ ...current, [language]: value }))}
            entry={tag.data.translations.find((item) => item.language === language)}
            busy={busy}
            required
            onSave={() => save(language)}
          />
        ))}
    </Stack>
  );
}

/** Edits and submits one target value without changing the original. */
function TranslationRow({
  language,
  value,
  onChange,
  entry,
  busy,
  required,
  multiline = false,
  onSave,
}: {
  language: Language;
  value: string;
  onChange: (value: string) => void;
  entry?: TranslationEntry;
  busy: boolean;
  required: boolean;
  multiline?: boolean;
  onSave: () => Promise<void>;
}): ReactElement {
  const { getLabel } = useLanguage();
  return (
    <Stack direction="row" spacing={1} alignItems="center">
      <TextField
        fullWidth
        multiline={multiline}
        label={getLabel(`moments.translation.language.${language}`)}
        InputProps={{
          startAdornment: (
            <InputAdornment position="start">
              <Box component="span" aria-hidden="true">
                {languageFlags[language]}
              </Box>
            </InputAdornment>
          ),
        }}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        helperText={translationStateLabel(getLabel, entry)}
      />
      <Button disabled={busy || (required && !value.trim())} onClick={() => void onSave()}>
        {getLabel("moments.translation.save")}
      </Button>
    </Stack>
  );
}
