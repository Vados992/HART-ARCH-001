"""Chromium touch viewports, real local HART API, synthetic login. See docs/SUPPORT_UA.md."""
import datetime, json, os, re, shutil, sys, time
from pathlib import Path
from playwright.sync_api import sync_playwright

api=sys.argv[1]
assert re.fullmatch(r'http://127\.0\.0\.1:[0-9]+',api)
dist=Path(__file__).resolve().parents[1]/"dist"
assert (dist/"index.html").exists()
day=(datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(days=3)).date().isoformat()
def route(r):
    url=r.request.url
    if not url.startswith(api+"/"):
        return r.abort()
    path=url[len(api):]
    if path.startswith('/api/v1/'):
        return r.continue_(url=api+path[4:])
    asset=(dist/('index.html' if path=='/' else path[1:])).resolve()
    if asset.is_relative_to(dist) and asset.is_file():
        return r.fulfill(path=asset)
    r.abort()
def load(role):
    page=ctx.new_page()
    page.set_default_timeout(6000)
    page.on('pageerror',lambda e: errors.append(str(e)))
    session=dict(access_token=role,token_type="Bearer",expires_at=int(time.time())+600,profile=dict(sub=role))
    page.add_init_script('sessionStorage.setItem("oidc.user:https://login.invalid:test",JSON.stringify('+json.dumps(session)+'))')
    page.goto(api)
    return page
def fits(page):
    page.evaluate("document.fonts.ready")
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1"),(width,page.locator("body").inner_text()[:250])
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM") or shutil.which("chromium"),args=['--disable-dev-shm-usage'])
    for width,height in [(320,640),(390,844),(412,915),(768,1024),(844,390)]:
        errors=[]
        ctx=browser.new_context(viewport=dict(width=width,height=height),is_mobile=True,has_touch=True,locale='uk-UA')
        ctx.route("**/*",route)
        p=load('vet')
        p.locator('.directions').wait_for()
        assert p.locator('.directions button').count()==12
        fits(p)
        p.get_by_text('Знайти послуги',exact=True).tap()
        p.get_by_text('Збігів немає').wait_for()
        for i,role in [(4,'doc'),(5,'psy')]:
            p.locator('.directions button').nth(i).tap()
            p.locator('[name=day]').fill(day)
            fits(p)
            p.locator('.accept input').check()
            p.get_by_text('Запросити зустріч',exact=True).tap()
            p.get_by_text('Очікує підтвердження',exact=True).wait_for()
            staff=load(role)
            staff.get_by_text("Підтвердити",exact=True).tap()
            staff.get_by_text("Підтверджено",exact=True).wait_for()
            fits(staff)
            staff.close()
            p.get_by_text("Оновити",exact=True).tap()
            p.get_by_text("Підтверджено",exact=True).wait_for()
            fits(p)
            p.get_by_text('Відкликати',exact=True).tap()
            p.get_by_text('Запросити зустріч',exact=True).wait_for()
            p.get_by_text('Головна',exact=True).tap()
            p.locator('.directions').wait_for()
        assert not errors,errors
        print(f'{width}x{height}: search and both visit flows passed',flush=True)
        ctx.close()
    browser.close()
