import {expect, test} from './utils_e2e.ts';

test('share a snippet, read it highlighted, delete it', async ({page}) => {
  await page.goto('/');
  await page.locator('textarea[name=content]').fill('fn main() {\n    println!("hi");\n}\n');
  await page.locator('input[name=name]').fill('main.rs');
  await page.getByRole('button', {name: 'Поделиться'}).click();

  await expect(page).toHaveURL(/\/[A-Za-z0-9]{8}$/);
  await expect(page.locator('h1')).toHaveText('main.rs');
  await expect(page.getByText('Rust', {exact: false}).first()).toBeVisible();
  await expect(page.locator('.paste-code > .chroma')).toContainText('println!');

  // the paste shows up in the author's list
  const url = page.url();
  await page.goto('/');
  await expect(page.locator('#paste-list .paste-item')).toHaveCount(1);

  await page.goto(url);
  page.once('dialog', (dialog) => dialog.accept());
  await page.getByRole('button', {name: 'Удалить'}).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.locator('#paste-list')).toHaveCount(0);
});

test('delete from the list without reloading', async ({page}) => {
  await page.goto('/');
  await page.locator('textarea[name=content]').fill('one');
  await page.getByRole('button', {name: 'Поделиться'}).click();
  await page.goto('/');
  await page.locator('textarea[name=content]').fill('two');
  await page.getByRole('button', {name: 'Поделиться'}).click();
  await page.goto('/');

  await expect(page.locator('#paste-list .paste-item')).toHaveCount(2);
  await page.locator('#paste-list .paste-item').first().getByRole('button', {name: 'удалить'}).click();
  await expect(page.locator('#paste-list .paste-item')).toHaveCount(1);
});
