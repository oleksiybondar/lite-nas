import { ConfirmActionDialog } from "@lite-nas/dialogs";
import { useLanguage } from "@lite-nas/language";
import DeleteOutlineIcon from "@mui/icons-material/DeleteOutline";
import Alert from "@mui/material/Alert";
import IconButton from "@mui/material/IconButton";
import type { ReactElement } from "react";
import { useState } from "react";
import { deleteGallery } from "./moments-data";
import type { GalleryRecord } from "./schemas";

const deleteButtonSx = {
  position: "absolute",
  top: 8,
  right: 88,
  zIndex: 1,
  opacity: 0,
  color: "error.main",
  bgcolor: "background.paper",
  boxShadow: 2,
  transition: "opacity 150ms ease",
  "&:hover": { bgcolor: "background.paper" },
} as const;

/** Lets the owner remove an album record after confirming that media files remain. */
export const GalleryDeleteButton = ({
  gallery,
  onDeleted,
}: {
  gallery: GalleryRecord;
  onDeleted: (id: string) => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const [open, setOpen] = useState(false);
  const [error, setError] = useState(false);
  return (
    <>
      <IconButton
        aria-label={getLabel("moments.feed.deleteAlbum").replace("{name}", gallery.name)}
        data-testid={`moments-delete-album-${gallery.id}`}
        className="moments-card-action"
        onClick={() => {
          setError(false);
          setOpen(true);
        }}
        size="small"
        sx={deleteButtonSx}
      >
        <DeleteOutlineIcon fontSize="small" />
      </IconButton>
      {error && <Alert severity="error">{getLabel("moments.feed.deleteAlbumFailed")}</Alert>}
      <ConfirmActionDialog
        open={open}
        title={getLabel("moments.feed.deleteAlbumTitle")}
        description={getLabel("moments.feed.deleteAlbumDescription").replace(
          "{name}",
          gallery.name,
        )}
        confirmLabel={getLabel("moments.feed.deleteAlbumConfirm")}
        onClose={() => setOpen(false)}
        onConfirm={async () => {
          try {
            await deleteGallery(gallery.id);
            setOpen(false);
            onDeleted(gallery.id);
          } catch {
            setError(true);
            throw new Error(getLabel("moments.feed.deleteAlbumFailed"));
          }
        }}
      />
    </>
  );
};
