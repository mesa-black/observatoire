# Sharing cards

One 1200×630 image per relevé (`public/cards/releve-N.png`), what LinkedIn and
others show under a link.

From relevé 4 on, the card is the relevé's own page in its `?carte` mode: the
figures are the ones its chapô computes (`carte` in `public/app.js`), the look
is in `public/site.css`. Photograph it once the relevé's measurement is final,
and again after any re-measure:

    make run                                  # or the server's preview link
    make console CMD="app:apercu 4"           # the relevé's preview link
    FIREFOX=firefox sh bin/carte http://localhost:8080/apercu/4/<token>

Relevés 1 to 3 were drawn from `releve-N.html` with the site's own fonts, their
figures copied by hand (relevé 3's said 31 when the page said 33):

    podman run --rm -v "$PWD:/s:Z" docker.io/zenika/alpine-chrome:124 --no-sandbox --headless \
      --hide-scrollbars --timeout=5000 --window-size=1200,630 \
      --screenshot=/s/public/cards/releve-1.png file:///s/cards/releve-1.html

The LinkedIn text of a relevé (admin) still carries its figures by hand:
check them against the card before posting.
