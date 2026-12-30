#!/usr/bin/env python3
"""Builds data/eua_prices.csv (header `date,price`, D19) from three free official
sources, downloaded by this script:

  1. EEA: EUA futures prices, 2005 to 15 August 2011, daily.
  2. EEX: German spot auctions (PDF reports), late 2011, weekly.
  3. EEX: primary auction reports, 2012 to the current year.

Usage, from the project root:
    python3 data/build_eua_prices.py            # writes data/eua_prices.csv
    python3 data/build_eua_prices.py -o x.csv   # another output file

Needs pandas, openpyxl, xlrd and the `pdftotext` command (poppler-utils).
"""
import argparse
import datetime as dt
import glob
import os
import re
import subprocess
import tempfile
import urllib.request
import warnings
import zipfile

import openpyxl
import pandas as pd

warnings.filterwarnings("ignore")  # openpyxl complains about the style of the EEX files

EEA_URL = (
    "https://www.eea.europa.eu/en/analysis/maps-and-charts/eua-future-prices-200520132011/"
    "eua-future-prices-200520132011-excel-file/@@download/file"
)
EEX_ARCHIVE = (
    "https://www.eex.com/fileadmin/EEX/Downloads/Markets/Environmentals/"
    "EUA_Emission_Spot_Primary_Market_Auction_Report/Archive_Reports/"
)
EEX_HISTORY_ZIP = EEX_ARCHIVE + "emission-spot-primary-market-auction-report-2012-2025-data.zip"
EEX_DE_ZIP = EEX_ARCHIVE + "de-history-results-emission-allowances-spot-data.zip"
EEX_CURRENT = "https://public.eex-group.com/eex/eua-auction-report/emission-spot-primary-market-auction-report-{year}-data.xlsx"

EEA_LAST_DAY = dt.date(2011, 8, 15)  # last day covered by the EEA file
EUA_CONTRACTS = {"T2PA", "T3PA"}  # phase 2 and 3/4 allowances (aviation EAA* excluded)


# download saves url to path, unless it already exists. A browser User-Agent is
# needed: some servers refuse the request otherwise.
def download(url, path):
    if not os.path.exists(path):
        request = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
        with urllib.request.urlopen(request, timeout=120) as response, open(path, "wb") as out:
            out.write(response.read())
    return path


# unzip_all extracts archive into folder, then the zips it contains
# (the German archive holds one zip per quarter).
def unzip_all(archive, folder):
    with zipfile.ZipFile(archive) as z:
        z.extractall(folder)
    for inner in glob.glob(os.path.join(folder, "**", "*.zip"), recursive=True):
        with zipfile.ZipFile(inner) as z:
            z.extractall(inner[:-4])


# read_eea_prices reads the EEA Excel file and returns {date: price}, taking the
# nearest December contract each weekday (phase 1 and phase 2 are never mixed).
def read_eea_prices(path):
    rows = list(openpyxl.load_workbook(path, read_only=True, data_only=True).worksheets[0].iter_rows(values_only=True))
    column = {name: i for i, name in enumerate(rows[0]) if name}

    def value(row, name):
        v = row[column[name]] if name in column else None
        return v if isinstance(v, (int, float)) and v > 0 else None

    prices = {}
    for row in rows[1:]:
        day = row[3]
        if not isinstance(day, dt.datetime):
            continue
        day, year = day.date(), day.year
        if day > EEA_LAST_DAY or day.weekday() >= 5:
            continue
        candidates = [f"EUA {year}", "EUA 2007", "EUA Spot"] if year <= 2007 else [f"EUA {year}", f"EUA {year + 1}"]
        price = next((value(row, c) for c in candidates if value(row, c)), None)
        if price:
            prices[day] = price
    return prices


# read_german_auctions reads the weekly German auction PDFs (via pdftotext) and
# returns {date: price} between the end of the EEA file and 2012.
def read_german_auctions(folder):
    prices = {}
    for pdf in sorted(glob.glob(os.path.join(folder, "**", "*.pdf"), recursive=True)):
        text = subprocess.run(["pdftotext", "-layout", pdf, "-"], capture_output=True, text=True).stdout
        date_match = re.search(r"auction on (\d{1,2} \w+ \d{4})", text)
        price_match = re.search(r"Auction Price\s+€\s*([\d.,]+)", text)
        if not (date_match and price_match):
            continue
        day = dt.datetime.strptime(date_match.group(1), "%d %B %Y").date()
        if EEA_LAST_DAY < day < dt.date(2012, 1, 1):
            prices[day] = float(price_match.group(1).replace(",", "."))
    return prices


# read_eex_report reads one yearly EEX auction report (.xls or .xlsx) and returns
# a DataFrame (date, contract, status, price, volume).
def read_eex_report(path):
    frames = []
    for sheet in pd.ExcelFile(path).sheet_names:
        raw = pd.read_excel(path, sheet_name=sheet, header=None)
        header = next((i for i in range(min(15, len(raw))) if raw.iloc[i].astype(str).str.contains("Auction Price").any()), None)
        if header is None:
            continue
        table = raw.iloc[header + 1:].copy()
        table.columns = [str(c).strip() for c in raw.iloc[header]]
        price = next(c for c in table.columns if c.startswith("Auction Price"))
        volume = next(c for c in table.columns if c.startswith("Auction Volume"))
        frames.append(pd.DataFrame({
            "date": pd.to_datetime(table["Date"], errors="coerce"),
            "contract": table["Contract"],
            "status": table["Status"] if "Status" in table else "successful",
            "price": pd.to_numeric(table[price], errors="coerce"),
            "volume": pd.to_numeric(table[volume], errors="coerce"),
        }).dropna(subset=["date", "price"]))
    return pd.concat(frames) if frames else pd.DataFrame()


# read_eex_auctions returns {date: price} from the successful EUA auctions; several
# auctions on one day give their volume-weighted mean.
def read_eex_auctions(paths):
    auctions = pd.concat([read_eex_report(p) for p in paths])
    auctions = auctions[
        auctions.contract.isin(EUA_CONTRACTS)
        & auctions.status.astype(str).str.lower().eq("successful")
        & auctions.volume.gt(0)
    ]
    auctions["day"] = auctions.date.dt.date
    prices = {}
    for day, group in auctions.groupby("day"):
        if day > EEA_LAST_DAY:
            prices[day] = (group.price * group.volume).sum() / group.volume.sum()
    return prices


# main downloads the sources, joins the three series (EEA, German auctions, EEX)
# and writes the CSV sorted by date, prices rounded to the cent.
def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("-o", "--output", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), "eua_prices.csv"))
    args = parser.parse_args()

    with tempfile.TemporaryDirectory() as tmp:
        eea = download(EEA_URL, os.path.join(tmp, "eea_eua_futures.xlsx"))
        unzip_all(download(EEX_HISTORY_ZIP, os.path.join(tmp, "eex_history.zip")), os.path.join(tmp, "eex_history"))
        unzip_all(download(EEX_DE_ZIP, os.path.join(tmp, "eex_de.zip")), os.path.join(tmp, "eex_de"))
        reports = glob.glob(os.path.join(tmp, "eex_history", "**", "*-data.xls*"), recursive=True)
        # Years after the archive: one file per year, when it exists.
        for year in range(2026, dt.date.today().year + 1):
            try:
                reports.append(download(EEX_CURRENT.format(year=year), os.path.join(tmp, f"eex_{year}.xlsx")))
            except OSError as err:
                print(f"EEX {year}: report not available ({err})")

        prices = read_eea_prices(eea)
        prices.update(read_german_auctions(os.path.join(tmp, "eex_de")))
        for day, price in read_eex_auctions(reports).items():
            prices.setdefault(day, price)

    series = pd.DataFrame(sorted(prices.items()), columns=["date", "price"])
    series.to_csv(args.output, index=False, float_format="%.2f")
    print(f"{len(series)} rows, from {series.date.iloc[0]} to {series.date.iloc[-1]} -> {args.output}")


if __name__ == "__main__":
    main()
