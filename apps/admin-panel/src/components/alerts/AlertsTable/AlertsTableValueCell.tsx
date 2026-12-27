import { AlertOccurrencesDialog } from "@components/alerts/AlertOccurrencesDialog";
import {
  buildAlertsStickyColumnSx,
  formatAlertLastValue,
} from "@components/alerts/AlertsTable/helpers";
import type { AlertDomain, AlertListItemDTO } from "@dto/alerts/alerts";
import TableCell from "@mui/material/TableCell";
import type { ReactElement } from "react";

type AlertsTableValueCellProps = {
  /**
   * Alert domain owning the occurrences endpoint.
   */
  domain: AlertDomain;
  /**
   * Alert item supplying the last recorded value fields.
   */
  item: AlertListItemDTO;
};

/**
 * Renders the last-value cell with primary emphasis for current measurements.
 */
export const AlertsTableValueCell = ({ domain, item }: AlertsTableValueCellProps): ReactElement => {
  return (
    <TableCell
      data-test-class="alerts-table-cell"
      data-test-name="value"
      data-test-tone="primary"
      sx={buildAlertsStickyColumnSx("value")}
    >
      <AlertOccurrencesDialog
        domain={domain}
        eventId={item.EventID}
        isNumericValue={item.LastValueNum !== null}
        triggerLabel={formatAlertLastValue(item)}
      />
    </TableCell>
  );
};
