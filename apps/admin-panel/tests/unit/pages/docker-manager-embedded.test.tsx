import { useRbac } from "@hooks/useRbac";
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
  render(<DockerManagerPage />);
  expect(screen.getByTestId("docker-manager-frame")).toHaveAttribute(
    "src",
    "/apps/docker-manager/",
  );
});

// Requirements: docker-manager/SR-001, docker-manager/IR-003.
test("other users cannot open the embedded Docker app", () => {
  stubDockerAccess(false);
  render(<DockerManagerPage />);
  expect(screen.queryByTestId("docker-manager-frame")).not.toBeInTheDocument();
});
