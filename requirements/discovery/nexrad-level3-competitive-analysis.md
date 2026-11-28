# NEXRAD Level III Software: Competitive Analysis

**Status:** Discovery, draft 1
**Date:** 2026-11-28
**Scope:** Software that receives, decodes, displays or processes NEXRAD (WSR-88D) **Level III** products. Covers both proprietary and open-source options.

> **About prices:** Prices come from vendor listings and third-party app-price trackers as of November 2026. App-store prices change often. Check every price on the vendor's own page before using it in a business case. Items marked ⚠️ could not be confirmed from a primary source.

---

## 1. Executive summary

We compared six options that cover the range of the market:

| # | Option | Type | License / cost model | Primary platform |
|---|--------|------|----------------------|------------------|
| 1 | **GRLevel3** (Gibson Ridge Software) | Proprietary | One-time perpetual license | Windows desktop |
| 2 | **RadarScope** (DTN) | Proprietary | Paid app plus annual or monthly "Pro" tiers | iOS, Android, macOS, Windows |
| 3 | **RadarOmega** | Proprietary | Paid app plus Gamma / Beta / Alpha subscriptions | iOS, Android, Web/Desktop (Win/Mac/Linux) |
| 4 | **Supercell Wx** | Open source (MIT) | Free | Windows, Linux (macOS in newer builds) |
| 5 | **NOAA Weather & Climate Toolkit (WCT)** | Free, government-built | Free | Java desktop (Windows primary) |
| 6 | **MetPy + Py-ART** (Unidata / ARM-DOE) | Open source (BSD-3) | Free | Python libraries (any OS) |

**Key takeaways**

1. **The consumer and prosumer viewer market is crowded and mature.** RadarScope and RadarOmega lead on mobile. GRLevel3 is the long-standing Windows reference. Beating them on "a nicer radar viewer" alone would be hard.
2. **Open-source viewers are now credible.** Supercell Wx copies much of the GRLevelX workflow (placefiles, live Level II/III, alerts) at no cost. It is a single-maintainer desktop app with no mobile, web or API story.
3. **The developer and data layer is open but fragmented.** MetPy and Py-ART decode Level III well but are research tools, not products. Nobody offers a well-documented **Level III decoding / streaming API or service** for developers.
4. **The clearest gaps** are web-native delivery, developer APIs, archive analytics and AI/derived products (for example automated storm summaries or alert explanations). These match the direction of our existing parser work. See §7.

---

## 2. Background: what Level III is and where it comes from

- **Level II** is the base moment data (reflectivity, velocity, spectrum width, dual-pol) at full resolution, for every elevation.
- **Level III** is the set of ~40+ **derived products** that the RPG (Radar Product Generator) computes from Level II. They are smaller, single-elevation or analytical products, sent in the NIDS / "Product Specification" binary format (message header, product description block, symbology / graphic / tabular blocks, often bzip2- or zlib-compressed).
- **Common product families:**
  - Base and super-res moments: `N0B` (super-res reflectivity), `N0G` (super-res velocity), plus legacy `N0Q`/`N0U` and tilts `N1*`–`N3*`. ⚠️ NWS added the super-res `N0B`/`N0G` products in 2022 and the legacy products are being phased out. Confirm current status with the ROC.
  - Dual-pol: `N0X` (ZDR), `N0C` (CC), `N0K` (KDP), `HHC` / `N0H` (hydrometeor classification), `ML` (melting layer).
  - Precipitation: `DAA`, `DTA`, `DPR` (instantaneous rate), `DSP`, `DHR`, `OHA`/`STA` legacy accumulations.
  - Derived and analytical: `EET` (enhanced echo tops), `DVL` (digital VIL), `NST` (storm tracking), `NHI` (hail index), `NMD` (mesocyclone), `NTV` (TVS), `NVW` (VAD wind profile).
  - TDWR (terminal Doppler radar) products also use the Level III format.
- **Public distribution paths (all free):**
  - NWS `tgftp` / radar server directories: near-real-time latest products per site.
  - **Unidata / NOAA Open Data (NODD) on AWS:** `unidata-nexrad-level3` bucket, real-time plus rolling archive.
  - **NOAAPORT / Unidata LDM / IDD:** push feed, lowest latency, needs an LDM node.
  - **NCEI archive:** long-term historical Level III (bulk orders and HAS).

Every option below gets its data from one or more of these free sources. **The data is a commodity. Products compete on decoding coverage, latency, display and workflow.**

Reference: [NOAA ROC: What are Level III data?](https://roc.noaa.gov/WSR88D/Level_III/Level3Info.aspx), [NCEI Level 3 product metadata](https://www.ncei.noaa.gov/metadata/geoportal/rest/metadata/item/gov.noaa.ncdc:C00708/html)

---

## 3. Option profiles

### 3.1 GRLevel3 (Gibson Ridge Software, LLC): proprietary

| | |
|---|---|
| **What it is** | The longest-running dedicated Level III viewer for Windows. It is the Level III member of the GRLevelX family (GR2Analyst and GRLevel2 handle Level II). |
| **License / cost** | Proprietary, one-time perpetual license. ⚠️ Historically about **$80 one-time**. For comparison, the sister product GR2Analyst is listed at about $250 one-time. |
| **Platforms** | Windows only. |
| **Data** | Live Level III from NWS radar servers or third-party polling servers. Can load local archive files. |
| **Level III coverage** | Broad. Base, dual-pol, precip, storm attribute tables (hail, meso, TVS), storm tracks. |
| **Differentiators** | **Placefiles** (a de-facto standard for overlays such as spotter positions, warnings and lightning), color tables, GIS shapefile overlays, polling-server ecosystem, very low hardware needs. |
| **Weaknesses** | Dated UI. Windows-only. No mobile. No API. Small vendor with little public roadmap. Level III only (Level II needs a separate purchase). |
| **Target users** | Storm chasers, spotters, broadcast hobbyists, emergency-management volunteers. |

Sources: [Wikipedia: GRLevelX](https://en.wikipedia.org/wiki/GRLevelX), [AlternativeTo: GRLevel3](https://alternativeto.net/software/grlevel3/about), [AlternativeTo: GR2Analyst](https://alternativeto.net/software/gr2analyst/about)

### 3.2 RadarScope (DTN): proprietary

| | |
|---|---|
| **What it is** | The best-known professional-grade mobile radar app, now owned by DTN. It shows Level III (and Level II super-res) data with little processing ("what the radar sees"). |
| **License / cost** | Paid base app plus optional subscriptions. Third-party trackers (March 2026) list **Pro Tier 1 at $9.99/yr** and **Pro Tier 2 at $14.99 and $99.99** (likely monthly and annual). ⚠️ Confirm on the App Store. |
| **Platforms** | iOS, iPadOS, macOS, Android, Windows. Subscriptions are shared across Apple platforms. |
| **Data** | DTN-hosted feed of NEXRAD, TDWR and selected non-US radars. Fast and reliable. |
| **Level III coverage** | All key base and dual-pol products, storm tracks, warnings. Tier 1 adds lightning and more frames. Tier 2 adds Level II super-res, a **30-day archive**, and non-US radars (per vendor tier description). |
| **Differentiators** | Polished UX, low latency, trusted by NWS staff and chasers, SPC/NWS overlays, Spotter Network integration, cross-device sync. |
| **Weaknesses** | Subscription creep. Closed ecosystem. No data export or API. Little analytic tooling (no cross-sections or 3D). |
| **Target users** | Chasers, meteorologists, emergency managers, enthusiasts. |

Sources: [RadarScope: Managing Pro Subscriptions](https://radarscope.zendesk.com/hc/en-us/articles/8991863443730-Managing-Pro-Subscriptions), [App Pricing Lab: RadarScope IAP](https://apppricinglab.com/iap/apple/288419283), [Marlvel intel report (May 2026)](https://marlvel.ai/intel-report/weather/radarscope)

### 3.3 RadarOmega: proprietary

| | |
|---|---|
| **What it is** | A newer mobile-first competitor to RadarScope. Strong on visualization, including 3D volumetric views. |
| **License / cost** | **App $8.99** plus subscription tiers. Trackers list **Gamma $4.99/mo or ~$49.99/yr**, **Beta $8.99/mo or ~$89.99/yr**, **Alpha $11.99/mo or ~$119.99/yr**. Yearly prices vary slightly between sources. |
| **Platforms** | iOS, Android, web / desktop (Windows, Mac, Linux). Desktop needs any subscription. |
| **Data** | Level II and III, dual-pol, high-resolution single-site data. |
| **Level III coverage** | Base and dual-pol products, warnings, outlooks. Alpha adds **volumetric (3D) radar** and up to 250 frames. |
| **Differentiators** | 3D volumetric rendering, cross-platform including a web/desktop app, aggressive feature pace. |
| **Weaknesses** | Most complex pricing of the six. Some billing complaints (double charges reported in reviews). App rating around 3.5★ by one aggregator. No API or export. |
| **Target users** | Enthusiasts and chasers who want visual "wow" and 3D. |

Sources: [App Store: RadarOmega](https://apps.apple.com/us/app/radaromega/id1439881811), [radaromega.com](https://radaromega.com), [app.radaromega.com](https://app.radaromega.com), [App Pricing Lab: RadarOmega IAP](https://apppricinglab.com/iap/apple/1439881811), [Marlvel intel report](https://marlvel.ai/intel-report/weather/radaromega-doppler-radar-app)

### 3.4 Supercell Wx: open source (MIT)

| | |
|---|---|
| **What it is** | A free, open-source desktop app for live and archive **NEXRAD Level II and Level III** data and severe-weather alerts. Its workflow is close to GRLevelX. |
| **License / cost** | MIT. Free. |
| **Platforms** | Windows 10 (1809+) and 11, Linux. macOS appears in newer docs. |
| **Tech stack** | C++, Qt, OpenGL. Developed in the open on GitHub (`dpaulat/supercell-wx`). |
| **Data** | Pulls from the public NODD / AWS buckets (Level II and III) for live and archive data. NWS alerts. |
| **Level III coverage** | Per its docs, it *loads* most Level III products, but **some do not yet render**. Coverage is improving release to release. |
| **Differentiators** | Free. Placefile support (works with the GR ecosystem). Multi-pane layouts. Archive playback. Modern GPU rendering. Hackable source. |
| **Weaknesses** | Mostly a single maintainer (bus-factor risk). Desktop only. No mobile, web or API. Level III rendering is incomplete. Pre-1.0 versioning. |
| **Target users** | Hobbyists and GRLevelX users who want a free or Linux option. Developers who want reference C++ decoding code. |

Sources: [GitHub: dpaulat/supercell-wx](https://github.com/dpaulat/supercell-wx), [Supercell Wx docs](https://supercell-wx.readthedocs.io/en/stable/), [FAQ](https://supercell-wx.readthedocs.io/en/stable/getting-started/faq.html), [Level 3 feature page](https://supercell-wx.readthedocs.io/en/v0.4/_sources/features/nexrad-l3.rst.txt), [LinuxLinks review](https://www.linuxlinks.com/supercell-wx-advanced-desktop-weather-radar-viewer/), [StormTrack thread](https://stormtrack.org/threads/open-source-weather-radar-software-supercell-wx.32393)

### 3.5 NOAA Weather & Climate Toolkit (NCEI): free, government-built

| | |
|---|---|
| **What it is** | NCEI's official free tool for viewing and **converting** NEXRAD Level II, Level III and TDWR data (plus satellite and model data). |
| **License / cost** | Free (US government). ⚠️ The source is not run as a community open-source project. Treat it as "free binary" rather than "open source". |
| **Platforms** | Java desktop. Windows is primary. NCEI says Mac and Linux support is "under consideration". |
| **Current version** | 4.9.x (4.9.1: library updates; 4.9.0: changed NODD Level II bucket location). |
| **Level III coverage** | "Most" Level III products, including newer ones such as Power Removed Control (PRC) and Rain Rate Classification. |
| **Differentiators** | **Export / conversion**: GeoTIFF, Shapefile, NetCDF, KMZ/Google Earth, CSV, animated GIF/video. Batch processing. Direct link to the **NCEI historical archive**. The authoritative "reference decoder". |
| **Weaknesses** | Clunky UI. Not built for real-time situational awareness. Slow release pace. Java dependency. No mobile. |
| **Target users** | Researchers, GIS analysts, insurance and forensic meteorologists, educators. |

Sources: [NCEI: Weather & Climate Toolkit](https://ncei.noaa.gov/products/weather-climate-toolkit), [WCT new features](https://ncdc.noaa.gov/wct/newfeatures.php), [WCT overview PDF (2024)](https://www.ncei.noaa.gov/sites/g/files/anmtlf171/files/2024-03/Weather-and-Climate-Toolkit.pdf)

### 3.6 MetPy + Py-ART: open-source developer libraries (BSD-3)

| | |
|---|---|
| **What it is** | Python libraries, not end-user apps. **MetPy** (Unidata) has `metpy.io.Level3File`, a broad NIDS decoder. **Py-ART** (ARM / DOE) has `pyart.io.read_nexrad_level3`, which maps Level III into its `Radar` object for processing and plotting. |
| **License / cost** | BSD-3-Clause. Free. |
| **Platforms** | Any OS with Python. Runs on servers, notebooks and cloud functions. |
| **Data** | Reads local files or `s3://unidata-nexrad-level3/...` directly (Py-ART supports anonymous S3 access). Handles bzip2/zlib-compressed products. |
| **Level III coverage** | MetPy decodes by **packet type** (radial, raster, wind barbs, digital precipitation, and more), so it covers most products, including graphic and tabular ones. Py-ART focuses on gridded and radial products for science workflows. Known issues: some NOAA tarball extracts and WMO headers need preprocessing. |
| **Differentiators** | Scriptable and composable with xarray, Cartopy and matplotlib. Free archive analytics at scale. Best base for building **our own** pipelines. |
| **Weaknesses** | No real-time UI, alerting or productization. Python performance limits for high-rate live ingest. Not every product is fully decoded or documented. |
| **Target users** | Researchers, data engineers, and teams building custom products (that includes us). |

Sources: [MetPy Level3File API](https://unidata.github.io/MetPy/v0.8/api/generated/metpy.io.Level3File.html), [MetPy Level 3 example](https://unidata.github.io/MetPy/dev/examples/formats/NEXRAD_Level_3_File.html), [MetPy I/O](https://unidata.github.io/MetPy/dev/api/generated/metpy.io.html), [Py-ART read_nexrad_level3](https://pyart.readthedocs.io/en/latest/API/generated/pyart.io.read_nexrad_level3.html), [Py-ART Level 3 reader source](https://pyart.readthedocs.io/en/latest/_modules/pyart/io/nexradl3_read.html), [Py-ART AWS example](https://pyart.readthedocs.io/en/latest/examples/io/plot_nexrad_data_aws.html), [pyart-users: NOAAPORT Level III](https://groups.google.com/g/pyart-users/c/5PqUw4xsV7I), [pyart-users: unsupported format](https://groups.google.com/g/pyart-users/c/pARJkf_hBM8)

---

## 4. Feature comparison matrix

Legend: ● strong / full ◐ partial / limited ○ none / not applicable

| Capability | GRLevel3 | RadarScope | RadarOmega | Supercell Wx | NOAA WCT | MetPy / Py-ART |
|---|:-:|:-:|:-:|:-:|:-:|:-:|
| Open source | ○ | ○ | ○ | ● MIT | ◐ free, not OSS | ● BSD-3 |
| Up-front cost | ~$80 one-time ⚠️ | App + $10–100/yr | $8.99 + $50–120/yr | Free | Free | Free |
| Windows desktop | ● | ● | ● | ● | ● | ◐ (code) |
| macOS / Linux | ○ | ● / ○ | ● / ● | ◐ / ● | ◐ / ◐ | ● |
| Mobile (iOS / Android) | ○ | ● | ● | ○ | ○ | ○ |
| Web / browser | ○ | ○ | ● | ○ | ○ | ○ |
| Level III base + dual-pol | ● | ● | ● | ◐ | ● | ● |
| Level III graphic / tabular (storm attrs, meso, TVS, hail) | ● | ● | ◐ | ◐ | ● | ◐ (MetPy) |
| Level II support | ○ (separate product) | ● (Tier 2) | ● | ● | ● | ● |
| Real-time / low latency | ● | ● | ● | ● | ◐ | ◐ (DIY) |
| Historical archive | ◐ local files | ◐ 30-day (Tier 2) | ◐ | ● (NODD) | ● (NCEI) | ● (S3 / NCEI) |
| Warnings / alerts overlay | ● | ● | ● | ● | ◐ | ○ |
| Placefiles / custom overlays | ● | ○ | ○ | ● | ◐ shapefiles | ● (code) |
| 3D / volumetric / cross-section | ○ | ○ | ● (Alpha) | ○ | ◐ | ◐ (code) |
| GIS / data export | ◐ | ○ | ○ | ○ | ● | ● |
| Batch / automation | ○ | ○ | ○ | ○ | ● | ● |
| Developer API / SDK | ○ | ○ | ○ | ◐ (source) | ○ | ● |
| Vendor / maintainer health | Small vendor | Large (DTN) | Small, fast-moving | Single maintainer | Government | Institutional (Unidata, ARM) |

---

## 5. Positioning map

```
                     End-user / situational awareness
                                    ▲
           RadarScope ●             │            ● RadarOmega
                                    │
              GRLevel3 ●            │
                                    │       ● Supercell Wx
  Proprietary ◄─────────────────────┼─────────────────────► Open / free
                                    │
                                    │       ● NOAA WCT
                                    │
                                    │            ● MetPy / Py-ART
                                    ▼
                    Developer / analysis / data processing
```

**The empty space** is the lower-left and centre: a **commercial-grade but developer-facing Level III service**. It would offer a web/API-first decode → normalize → stream → derived-insight layer. None of the six serve it.

---

## 6. SWOT by segment

**Proprietary viewers (GRLevel3, RadarScope, RadarOmega)**
- *Strengths:* polish, reliability, brand trust, loyal user communities.
- *Weaknesses:* closed data, no APIs, subscription fatigue (RadarOmega and RadarScope), aging platform (GRLevel3).
- *Opportunity for us:* integrations they cannot offer (API, export, automation, AI summaries).
- *Threat to us:* they set the bar for UX and latency. Any viewer we ship will be judged against RadarScope.

**Open / free (Supercell Wx, WCT, MetPy / Py-ART)**
- *Strengths:* zero cost, transparency, reusable decoders and reference code.
- *Weaknesses:* maintainer risk, incomplete product rendering, research-grade UX.
- *Opportunity for us:* use them as **reference implementations and test oracles** for our own decoder. Check licence compatibility: MIT and BSD-3 are permissive.
- *Threat to us:* low barrier to entry. Our value must come from service, reliability and derived insight, not decoding alone.

---

## 7. Implications for our product (initial hypotheses)

1. **Don't compete head-on as a mobile viewer.** RadarScope and RadarOmega own that space.
2. **Candidate positioning:** a *web-native, API-first Level III platform*:
   - Ingest from NODD S3 / LDM → decode all products (including graphic and tabular ones) → normalize to JSON, GeoJSON or Arrow → stream over WebSocket.
   - A web PPI viewer as the reference client.
   - Derived and AI layer: storm-cell summaries, alert explanations, archive search ("show every TVS within 20 km of X since 2015").
3. **Build vs. reuse:**
   - Use **MetPy `Level3File`** as the test oracle for decoder correctness: same file, same values.
   - Study **Supercell Wx** (MIT) for rendering and placefile handling.
   - Use **NOAA WCT** to validate GIS exports.
4. **Placefile compatibility** is cheap to add and gives us the GRLevelX / Supercell Wx overlay ecosystem.
5. **Must-match baseline** (table stakes): N0B/N0G and dual-pol rendering, NWS warning polygons, under 60 s data latency, animation loop, site auto-selection.

---

## 8. Open questions and next steps

- [ ] Confirm current prices on vendor pages (GRLevel3, RadarScope tiers, RadarOmega tiers).
- [ ] Hands-on trial: install GRLevel3 (trial), RadarScope, RadarOmega, Supercell Wx and WCT. Time "open app → see N0B for KTLX". Record latency against the NODD timestamp.
- [ ] Build a Level III product-coverage checklist (per product code) and score each option against it.
- [ ] Decide the target user persona: chaser/enthusiast, emergency manager, developer, or enterprise (insurance, utilities, media).
- [ ] Evaluate adjacent / honourable mentions:
  - **GR2Analyst** (Level II, 3D)
  - **Unidata AWIPS CAVE / IDV**
  - **WSV3 Tactical**
  - **Baron Threat Net / Baron Lynx**
  - **Weather Decision Technologies (WDT/DTN) APIs**
  - **wradlib**
- [ ] Validate the data-licensing position. NEXRAD data is public domain. Check the terms for third-party feeds (DTN, polling servers).
