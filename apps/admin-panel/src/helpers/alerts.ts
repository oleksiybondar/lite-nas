import type {
  AlertCategory,
  AlertDomain,
  AlertFilterDTO,
  AlertSeverity,
  AlertsFilterState,
} from "@dto/alerts/alerts";

const defaultPage = 1;
const defaultPageSize = 20;

/** Translatable navigation titles shared by route headings and sidebar links. */
export const alertCategoryTitles: Record<AlertCategory, string> = {
  "active-unacknowledged": "Active and unacknowledged alerts",
  active: "Active alerts",
  unacknowledged: "Unacknowledged alerts",
  all: "All alerts",
};

const alertSummarySuffix: Record<AlertCategory, string> = {
  "active-unacknowledged": "ActiveUnacknowledged",
  active: "Active",
  unacknowledged: "Unacknowledged",
  all: "History",
};

/**
 * Browser-facing query state that uniquely identifies one alerts list slice.
 */
export type AlertsQueryState = AlertsFilterState & {
  category: AlertCategory;
  domain: AlertDomain;
  page: number;
  pageSize: number;
};

/**
 * Returns the default alerts page number used by the provider state.
 */
export const getDefaultAlertsPage = (): number => {
  return defaultPage;
};

/**
 * Returns the default alerts page size used by the provider state.
 */
export const getDefaultAlertsPageSize = (): number => {
  return defaultPageSize;
};

/**
 * Builds the browser route path for one alerts domain/category page.
 */
export const buildAlertsRoutePath = (domain: AlertDomain, category: AlertCategory): string => {
  return `/alerts/${domain}/${category}`;
};

/**
 * Builds the gateway list path for one alerts domain/category page and filter state.
 */
export const buildAlertsListPath = ({
  category,
  categoryFilter,
  domain,
  page,
  pageSize,
  priorityFilter,
  severityFilter,
  sourceFilter,
}: AlertsQueryState): string => {
  const searchParams = new URLSearchParams({
    page: String(page),
    size: String(pageSize),
  });

  const filters = buildAlertsFilters({
    categoryFilter,
    priorityFilter,
    severityFilter,
    sourceFilter,
  });
  if (category === "unacknowledged") {
    filters.push({ key: "acknowledged", condition: "eq", values: ["false"] });
  }

  for (const filter of filters) {
    searchParams.append("filters", JSON.stringify(filter));
  }

  return `${buildAlertsCategoryBasePath(domain, category)}?${searchParams.toString()}`;
};

/**
 * Builds the gateway occurrences path for one alert event identifier.
 */
export const buildAlertOccurrencesPath = (domain: AlertDomain, eventId: string): string => {
  return `/api/alerts/${domain}/${encodeURIComponent(eventId)}/occurrences`;
};

/**
 * Builds one stable TanStack query key for an alerts list slice.
 */
export const buildAlertsQueryKey = ({
  category,
  categoryFilter,
  domain,
  page,
  pageSize,
  priorityFilter,
  severityFilter,
  sourceFilter,
}: AlertsQueryState): readonly unknown[] => {
  return [
    "alerts",
    domain,
    category,
    page,
    pageSize,
    {
      categoryFilter: sortStrings(categoryFilter),
      priorityFilter: sortNumbers(priorityFilter),
      severityFilter: sortSeverities(severityFilter),
      sourceFilter: sortStrings(sourceFilter),
    },
  ] as const;
};

/**
 * Builds one stable TanStack query key for an alert occurrences dataset.
 */
export const buildAlertOccurrencesQueryKey = (
  domain: AlertDomain,
  eventId: string,
): readonly unknown[] => {
  return ["alerts", domain, "occurrences", eventId] as const;
};

/**
 * Builds the gateway filter objects for the current alerts UI state.
 */
export const buildAlertsFilters = ({
  categoryFilter,
  priorityFilter,
  severityFilter,
  sourceFilter,
}: AlertsFilterState): AlertFilterDTO[] => {
  const filters: AlertFilterDTO[] = [];

  if (categoryFilter.length > 0) {
    filters.push({
      condition: "in",
      key: "category",
      values: sortStrings(categoryFilter),
    });
  }

  if (sourceFilter.length > 0) {
    filters.push({
      condition: "in",
      key: "source",
      values: sortStrings(sourceFilter),
    });
  }

  if (priorityFilter.length > 0) {
    filters.push({
      condition: "in",
      key: "priority",
      values: sortNumbers(priorityFilter).map(String),
    });
  }

  if (severityFilter.length > 0) {
    filters.push({
      condition: "in",
      key: "severity",
      values: sortSeverities(severityFilter),
    });
  }

  return filters;
};

/**
 * Builds the browser-facing title for one alerts route slice.
 */
export const buildAlertsPageTitle = (
  category: AlertCategory,
  getLabel: (key: string) => string,
): string => getLabel(`navigation.${alertCategoryTitles[category]}`);

/**
 * Builds the browser-facing summary for one alerts route slice.
 */
export const buildAlertsPageSummary = (
  domain: AlertDomain,
  category: AlertCategory,
  getLabel: (key: string) => string,
): string => getLabel(`admin.landing.${domain}Alerts${alertSummarySuffix[category]}`);

/**
 * Formats one route-safe alerts segment for display.
 */
export const formatAlertsLabel = (value: string): string => {
  return value.slice(0, 1).toUpperCase() + value.slice(1).replaceAll("-", " ");
};

/**
 * Returns the initial empty filter state for shared alerts pages.
 */
export const createEmptyAlertsFilterState = (): AlertsFilterState => {
  return {
    categoryFilter: [],
    priorityFilter: [],
    severityFilter: [],
    sourceFilter: [],
  };
};

const buildAlertsCategoryBasePath = (domain: AlertDomain, category: AlertCategory): string => {
  if (category === "all" || category === "unacknowledged") {
    return `/api/alerts/${domain}`;
  }

  const endpoint = category === "active-unacknowledged" ? "unacknowledged" : category;
  return `/api/alerts/${domain}/${endpoint}`;
};

const sortStrings = (values: string[]): string[] => {
  return [...values].sort((first, second) => first.localeCompare(second));
};

const sortNumbers = (values: number[]): number[] => {
  return [...values].sort((first, second) => first - second);
};

const sortSeverities = (values: AlertSeverity[]): AlertSeverity[] => {
  return [...values].sort((first, second) => first.localeCompare(second)) as AlertSeverity[];
};
