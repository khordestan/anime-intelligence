import {test,expect} from "@playwright/test";
test("catalog pages preserve filters and retry the failed destination",async({page})=>{
 let attempts=0;const cursors:string[]=[];
 const headers={"Access-Control-Allow-Origin":"http://127.0.0.1:3000","Access-Control-Allow-Headers":"Authorization, Content-Type"};
 await page.route("http://localhost:8080/api/v1**",async route=>{
 const u=new URL(route.request().url()),path=u.pathname.replace("/api/v1","");
 const send=(body:unknown,status=200)=>route.fulfill({status,headers,contentType:"application/json",body:JSON.stringify(body)});
 if(route.request().method()==="OPTIONS")return route.fulfill({status:204,headers});
 if(path==="")return send({authenticationRequired:false});
 if(path==="/tracker")return send({items:[]});
 if(path==="/anime"){
  if(!u.searchParams.has("mediaType")) {
   if(u.searchParams.get("cursor")==="start" && u.searchParams.get("q")==="") {
    return send({items:[{id:"10000000-0000-4000-8000-000000000001",title:"Synthetic Browsable Title",mediaType:"TV"}]});
   }
   return send({items:[]});
  }
  expect(u.searchParams.get("mediaType")).toBe("TV");
  const cursor=u.searchParams.get("cursor")??"";cursors.push(cursor);
  if(cursor==="page-two"&&attempts++===0)return send({},500);
  return send({items:[{id:"10000000-0000-4000-8000-000000000001",title:cursor==="start"?"Synthetic First Page":"Synthetic Second Page",mediaType:"TV"}],...(cursor==="start"?{nextCursor:"page-two"}:{})});
 }
 return send({},404);
 });
 await page.goto("/");
 const browse = page.getByRole("button", { name: "Browse catalog", exact: true });
 await browse.click();
 await expect(page.getByText("Synthetic Browsable Title", { exact: true })).toBeVisible();
 await browse.click();
 await expect(page.getByText("Synthetic Browsable Title", { exact: true })).toHaveCount(0);
 await page.getByRole("button",{name:"Catalog filters",exact:true}).click();
 await page.getByLabel("Catalog format",{exact:true}).selectOption("TV");
 await page.getByRole("button",{name:"Apply catalog filters",exact:true}).click();
 await expect(page.getByText("Synthetic First Page",{exact:true})).toBeVisible();
 await page.getByRole("button",{name:"Next catalog page",exact:true}).click();
 await expect(page.getByRole("button",{name:"Retry catalog search",exact:true})).toBeVisible();
 await expect(page.getByText("Synthetic First Page",{exact:true})).toBeVisible();
 await page.getByRole("button",{name:"Retry catalog search",exact:true}).click();
 await expect(page.getByText("Synthetic Second Page",{exact:true})).toBeVisible();
 await page.getByRole("button",{name:"Previous catalog page",exact:true}).click();
 await expect(page.getByText("Synthetic First Page",{exact:true})).toBeVisible();
 expect(cursors).toEqual(["start","page-two","page-two","start"]);
});

test("superseded catalog searches and pagination cancel the browser request", async ({ page }) => {
  const headers = {
    "Access-Control-Allow-Origin": "http://127.0.0.1:3000",
    "Access-Control-Allow-Headers": "Authorization, Content-Type",
  };
  let release = () => {};
  let requestHeld = () => {};
  let held = new Promise<void>(resolve => { requestHeld = resolve; });
  let block = new Promise<void>(resolve => { release = resolve; });
  const resetBarrier = () => {
    held = new Promise<void>(resolve => { requestHeld = resolve; });
    block = new Promise<void>(resolve => { release = resolve; });
  };
  await page.route("http://localhost:8080/api/v1**", async route => {
    const u = new URL(route.request().url());
    const path = u.pathname.replace("/api/v1", "");
    const send = (body: unknown) => route.fulfill({ headers, json: body });
    if (route.request().method() === "OPTIONS") return route.fulfill({ status: 204, headers });
    if (path === "") return send({ authenticationRequired: false });
    if (path === "/tracker") return send({ items: [] });
    if (path !== "/anime") return route.fulfill({ status: 404, headers, json: {} });
    const query = u.searchParams.get("q");
    const cursor = u.searchParams.get("cursor");
    if (!cursor) return send({ items: [] });
    if (query === "obsolete" || cursor === "held-page") {
      requestHeld();
      await block;
      return send({ items: [{ id: "10000000-0000-4000-8000-000000000011", title: "Obsolete response", mediaType: "TV" }] })
        .catch(() => {}); // Deliberately held after browser cancellation.
    }
    return send({
      items: [{ id: "10000000-0000-4000-8000-000000000012", title: query === "latest" ? "Current catalog result" : "Filtered catalog result", mediaType: "TV" }],
      ...(query === "latest" ? { nextCursor: "held-page" } : {}),
    });
  });

  await page.goto("/");
  const search = page.getByPlaceholder("Search starter catalog…");
  try {
    await search.fill("obsolete");
    await held;
    const cancelledSearch = page.waitForEvent("requestfailed", req => req.url().includes("q=obsolete"));
    await search.fill("latest");
    await expect(page.getByText("Current catalog result", { exact: true })).toBeVisible();
    expect((await cancelledSearch).failure()?.errorText).toContain("ERR_ABORTED");
    release();

    resetBarrier();
    await page.getByRole("button", { name: "Next catalog page", exact: true }).click();
    await held;
    const cancelledPage = page.waitForEvent("requestfailed", req => req.url().includes("cursor=held-page"));
    await page.getByRole("button", { name: "Catalog filters", exact: true }).click();
    await page.getByLabel("Catalog format", { exact: true }).selectOption("TV");
    // Reset the query as well; no pending pagination can write into the
    // new filter scope, even if the old mock tries to respond afterward.
    await page.getByRole("button", { name: "Apply catalog filters", exact: true }).click();
    await search.fill("filtered");
    await expect(page.getByText("Filtered catalog result", { exact: true })).toBeVisible();
    expect((await cancelledPage).failure()?.errorText).toContain("ERR_ABORTED");
    release();
    await expect(page.getByText("Obsolete response", { exact: true })).toHaveCount(0);
    await expect(page.getByText("Could not search catalog. Try again.", { exact: true })).toHaveCount(0);
  } finally {
    release();
  }
});
