// @vitest-environment jsdom

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { MomentsLayout } from "./MomentsLayout";

afterEach(cleanup);

test("the header shares the page's scroll area with its content", () => {
  render(
    <MomentsLayout header={<header data-testid="header">Moments</header>}>
      <div>Gallery content</div>
    </MomentsLayout>,
  );
  expect(screen.getByTestId("moments-app-scroll").contains(screen.getByTestId("header"))).toBe(
    true,
  );
});
