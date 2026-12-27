import { useRbac } from "@hooks/useRbac";
import { createTheme, ThemeProvider } from "@mui/material/styles";
import { DockerManagerPage } from "@pages/DockerManagerPage";
import { screen } from "@testing-library/react";
import { renderWithLanguage as render } from "@tests/unit/test-utils/language";

vi.mock("@hooks/useRbac");

/** Supplies the host-group guard used by the embedded route. */
const stubDockerAccess = (allowed: boolean): void => {
  vi.mocked(useRbac).mockReturnValue({ requireDocker: () => allowed } as ReturnType<
    typeof useRbac
  >);
};

// Requirements: docker-manager/IR-003.
test("authorized users see the separately shipped Docker app", () => {
  stubDockerAccess(true);
  render(<DockerManagerPage view="containers" />);
  expect(screen.getByTestId("docker-manager-frame")).toHaveAttribute(
    "src",
    "/apps/docker-manager/containers/",
  );
});

// Requirements: docker-manager/IR-003.
test("images route embeds the images page", () => {
  stubDockerAccess(true);
  render(<DockerManagerPage view="images" />);
  expect(screen.getByTestId("docker-manager-frame")).toHaveAttribute(
    "src",
    "/apps/docker-manager/images/",
  );
});

// Requirements: docker-manager/IR-003.
test("embedded page leaves the inventory heading to the iframe", () => {
  stubDockerAccess(true);
  render(<DockerManagerPage view="containers" />);
  expect(screen.queryByTestId("docker-manager-title")).not.toBeInTheDocument();
});

// Requirements: docker-manager/SR-001, docker-manager/IR-003.
test("other users cannot open the embedded Docker app", () => {
  stubDockerAccess(false);
  render(<DockerManagerPage view="containers" />);
  expect(screen.queryByTestId("docker-manager-frame")).not.toBeInTheDocument();
});

test("the topology frame publishes the admin panel's resolved mode", () => {
  stubDockerAccess(true);
  render(
    <ThemeProvider theme={createTheme({ palette: { mode: "dark" } })}>
      <DockerManagerPage view="topology" />
    </ThemeProvider>,
  );
  expect(screen.getByTestId("docker-manager-frame")).toHaveAttribute("data-lite-nas-theme", "dark");
});
