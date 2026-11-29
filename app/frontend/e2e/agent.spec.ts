import { expect, test, type Page } from "@playwright/test";
import { newAlert, newUser, signIn } from "./helpers";

async function ask(page: Page, message: string) {
  await page.getByRole("button", { name: "Open assistant" }).click();
  await page.getByLabel("Message").fill(message);
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByText(message, { exact: true })).toBeVisible();
}

test.describe("assistant panel", () => {
  test("shows the tool call and the streamed answer for the open alert", async ({ page }) => {
    const alert = await newAlert(page.request);
    await page.goto(`/alerts/${alert.id}`);

    await ask(page, "What is this alert?");

    await expect(page.getByText("Ran get_alert")).toBeVisible();
    // the fake agent puts the open record in its answer
    await expect(page.getByText(`Opened alert ${alert.id}.`)).toBeVisible();
  });

  test("opens an old chat from the list after a reload and starts a new one", async ({ page }) => {
    const alert = await newAlert(page.request);
    await page.goto(`/alerts/${alert.id}`);
    await ask(page, "Old question");
    await expect(page.getByText(`Opened alert ${alert.id}.`)).toBeVisible();

    await page.reload();
    await page.getByRole("button", { name: "Open assistant" }).click();
    await page.getByRole("button", { name: "Chats" }).click();
    await page.getByRole("button", { name: "Old question" }).click();

    await expect(page.getByText(`Opened alert ${alert.id}.`)).toBeVisible();
    await page.getByRole("button", { name: "New chat" }).click();
    await expect(page.getByText("Old question", { exact: true })).toHaveCount(0);
  });

  test("shows the error message of the stream", async ({ page }) => {
    const alert = await newAlert(page.request);
    await page.goto(`/alerts/${alert.id}`);

    await ask(page, "boom");

    await expect(page.getByRole("alert")).toHaveText("the assistant failed");
  });

  test("shows a message when the assistant is not available", async ({ page }) => {
    const alert = await newAlert(page.request);
    await page.goto(`/alerts/${alert.id}`);

    await ask(page, "down");

    await expect(page.getByRole("alert")).toHaveText("The assistant is not available.");
  });

  test("hides the chat button for a user without the execute grant", async ({ page }) => {
    const alert = await newAlert(page.request);
    const viewer = await newUser(page.request, ["viewer"]);
    await page.context().clearCookies();
    await signIn(page, viewer.username, viewer.password);

    await page.goto(`/alerts/${alert.id}`);

    await expect(page.getByRole("heading", { name: alert.title })).toBeVisible();
    await expect(page.getByRole("button", { name: "Open assistant" })).toHaveCount(0);
  });
});
