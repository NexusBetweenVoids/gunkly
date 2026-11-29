import { axe, expect, PASSWORD, test, uniq } from "./helpers";

test("admin users: a table of 10 a page, with search (accent-insensitive) and paging", async ({
  world,
}) => {
  const tag = uniq("pg");
  // At least 12 users share a unique tag, so searching for it gives two pages whatever else the server holds.
  for (let i = 0; i < 12; i++) {
    await world.admin.post("/admin/users", {
      username: `${tag}-${i}`,
      password: PASSWORD,
      displayName: `Pagé ${tag} ${i}`,
    });
  }
  const admin = await world.newUser({ admin: true });
  const { page } = await admin.open();
  await page.goto("/admin/users");

  const table = page.getByRole("table", { name: "Users" });
  await expect(table.getByRole("columnheader", { name: "Name" })).toBeVisible();
  await expect(table.getByRole("row")).toHaveCount(11); // heading row + 10 users

  const search = page.getByLabel("Search users");
  await search.fill(`page ${tag}`); // no accent, still finds "Pagé"
  await expect(page.getByText("1–10 of 12")).toBeVisible();
  await expect(page.getByText("Page 1 of 2")).toBeVisible();
  await expect(page.getByRole("button", { name: "Previous" })).toBeDisabled();
  await page.getByRole("button", { name: "Next" }).click();
  await expect(page.getByText("11–12 of 12")).toBeVisible();
  await expect(table.getByRole("row")).toHaveCount(3);
  await expect(page.getByRole("button", { name: "Next" })).toBeDisabled();

  // A new search starts on page 1.
  await search.fill(`${tag}-11`);
  await expect(page.getByText("1–1 of 1")).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Pages" })).toHaveCount(0);
  await expect(
    table
      .getByRole("row")
      .filter({ hasText: `${tag}-11` })
      .getByRole("button", { name: "Reset password" }),
  ).toBeVisible();
  await axe(page, "admin users table");

  await search.fill("zz-nobody-has-this-name");
  await expect(page.getByText("No users match your search.")).toBeVisible();
  await expect(page.getByRole("table")).toHaveCount(0);
});
