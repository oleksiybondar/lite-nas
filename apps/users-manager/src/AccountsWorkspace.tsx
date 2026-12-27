import { useLanguage } from "@lite-nas/language";
import AddIcon from "@mui/icons-material/Add";
import RefreshIcon from "@mui/icons-material/Refresh";
import SearchIcon from "@mui/icons-material/Search";
import {
  Alert,
  CircularProgress,
  IconButton,
  InputAdornment,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from "@mui/material";
import { type ReactElement, useState } from "react";
import { type AccountAction, AccountsActionDialog } from "./AccountsActionDialog";
import { AccountsInventory } from "./AccountsInventory";
import { useAccounts } from "./accounts-context";

/** Localized heading for each account inventory route. */
const viewTitleKeys = {
  overview: "accounts.overview",
  users: "accounts.users",
  "system-users": "accounts.systemUsers",
  groups: "accounts.groups",
};

/** Displays the selected account inventory and opens account actions. */
export const AccountsWorkspace = ({
  view,
}: {
  view: "overview" | "users" | "system-users" | "groups";
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { groups, loading, error } = useAccounts();
  const [search, setSearch] = useState("");
  const [action, setAction] = useState<AccountAction | null>(null);
  const [feedback, setFeedback] = useState("");
  const title = getLabel(viewTitleKeys[view]);
  const showError = () => setFeedback(getLabel("accounts.actionFailed"));
  return (
    <Stack spacing={2} data-testid={`accounts-${view}-page`}>
      <Typography variant="h4" data-testid="accounts-title">
        {title}
      </Typography>
      {view === "overview" && (
        <Typography color="text.secondary">{getLabel("accounts.overviewSummary")}</Typography>
      )}
      {view === "users" && (
        <AccountsUsersControls
          search={search}
          onSearch={setSearch}
          onCreate={() => setAction({ kind: "create" })}
        />
      )}
      {error && <Alert severity="error">{getLabel("accounts.loadFailed")}</Alert>}
      {feedback && <Alert severity="error">{feedback}</Alert>}
      {loading && <CircularProgress aria-label={getLabel("accounts.loading")} />}
      <AccountsInventory
        view={view}
        title={title}
        search={search}
        onAction={setAction}
        onError={showError}
      />
      <AccountsActionDialog
        action={action}
        groups={groups}
        onClose={() => setAction(null)}
        onError={showError}
      />
    </Stack>
  );
};

/** Renders search and account actions in the Users inventory toolbar. */
const AccountsUsersControls = ({
  search,
  onSearch,
  onCreate,
}: {
  search: string;
  onSearch: (value: string) => void;
  onCreate: () => void;
}): ReactElement => {
  const { getLabel } = useLanguage();
  const { loading, refresh } = useAccounts();
  return (
    <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
      <TextField
        label={getLabel("accounts.search")}
        name="accountsSearch"
        size="small"
        value={search}
        onChange={(event) => onSearch(event.target.value)}
        data-testid="accounts-search"
        sx={{ flex: 1, maxWidth: 480 }}
        slotProps={{
          input: {
            startAdornment: (
              <InputAdornment position="start">
                <SearchIcon />
              </InputAdornment>
            ),
          },
        }}
      />
      <Tooltip title={getLabel("accounts.refresh")}>
        <span>
          <IconButton
            aria-label={getLabel("accounts.refresh")}
            onClick={() => void refresh()}
            disabled={loading}
          >
            <RefreshIcon />
          </IconButton>
        </span>
      </Tooltip>
      <Tooltip title={getLabel("accounts.create")}>
        <span>
          <IconButton
            color="primary"
            aria-label={getLabel("accounts.create")}
            onClick={onCreate}
            disabled={loading}
            data-testid="accounts-create-button"
          >
            <AddIcon />
          </IconButton>
        </span>
      </Tooltip>
    </Stack>
  );
};
