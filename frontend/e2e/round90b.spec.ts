import { expect, test } from "./app";
import { connect, pkg, provider } from "./provider";

test.use({ seed: ["-lang", "en"] });

// A button that is disabled while its work runs drops the keyboard focus onto the page and
// does not take it back. The question of the regenerate button keeps it (control).
test("the pressed button of a package has the keyboard focus again when its work is done", async ({ page }) => {
  const srv = await provider();
  try {
    await connect(page, srv.url);
    await pkg(page);
    const at = () => page.evaluate(() => (document.activeElement === document.body ? "(page)" : (document.activeElement?.textContent ?? "").trim()));
    const save = page.getByRole("button", { name: "Save PDF", exact: true });
    const regen = page.getByRole("button", { name: "Regenerate CV", exact: true });

    // Control: a button without a call behind it keeps the focus.
    await page.getByRole("button", { name: "Company", exact: true }).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect.poll(at).toBe("Company");

    await regen.focus();
    await page.keyboard.press("Enter");
    await page.waitForTimeout(300);
    await expect(regen).toBeEnabled();
    await page.waitForTimeout(200);
    await expect.soft(regen, "after regenerating the CV").toBeFocused();

    await save.focus();
    await page.keyboard.press("Enter");
    await page.waitForTimeout(300);
    await expect(save).toBeEnabled();
    await page.waitForTimeout(200);
    await expect.soft(save, "after saving the PDF").toBeFocused();

    // Gone after the click: the first button of its row, not the one that says "applied".
    await page.getByRole("button", { name: "Mark as ready", exact: true }).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("button", { name: "Mark as ready", exact: true })).toHaveCount(0);
    await expect.soft(save, "after marking it as ready").toBeFocused();
  } finally {
    srv.close();
  }
});
