# 10. Fiscalité (`/dashboard/tax`)

Synthèses annuelles pour vous aider à remplir votre déclaration française. Choisissez l'**Année fiscale** en haut de page.

> Aide au calcul, pas un conseil fiscal. Vérifiez les montants et les règles en vigueur avant de déclarer.

## Crypto-actifs (formulaire 2086)
Liste des cessions imposables (date, actif, prix de cession, frais, plus ou moins-value) et valeurs des lignes **212** (valeur du portefeuille), **213** (prix de cession), **214** (frais), **220** (prix d'acquisition net). Les échanges crypto-crypto, non imposables, sont listés à part. Une mention « Exonéré » apparaît si le total des cessions reste sous le seuil.

## Compte-titres (formulaire 2074)
Cessions de l'année avec plus-values, moins-values et résultat net, ainsi que dividendes et intérêts.

## Enveloppes (PEA, assurance vie, PER, PEE)
Pour chaque enveloppe : date d'ouverture, **jalon** (5 ans PEA, 8 ans assurance vie) atteint ou à venir, versements et retraits, plafond et montant restant. Un PEE n'a pas de jalon : chaque versement est bloqué pendant ses 5 ans.

## Comptes détenus hors de France (formulaires 3916 et 3916-bis)
Les résidents fiscaux français déclarent chaque année leurs comptes à l'étranger, comptes d'actifs numériques compris. La liste montre les comptes ouverts, détenus ou clos pendant l'année fiscale, avec ce que demande le formulaire : établissement, adresse, site web, numéro de compte, dates d'ouverture et de clôture, nature du compte. **Exporter (CSV)** fournit la liste à recopier dans votre déclaration.

- **Pays** : celui du compte s'il est renseigné, sinon celui que vous avez indiqué sur son courtier, sinon celui de l'administrateur. La France s'entend de la métropole et des départements d'outre-mer. Un compte sans pays est listé mais **pas exporté** : il est peut-être détenu en France.
- **À compléter** liste ce qui manque, avec un lien vers l'endroit où le renseigner : le pays, le nom légal, l'adresse et le site web sur le courtier (**Modifier**), le reste sur le compte. Un administrateur peut renseigner les informations d'un courtier pour tout le monde (Administration > Courtiers).
- Un compte **archivé** sans date de clôture reste dans la liste chaque année : désarchivez-le, renseignez sa date de clôture, puis archivez-le de nouveau.
- Les **portefeuilles** (type Portefeuille crypto) sont exclus : le formulaire vise les comptes ouverts auprès d'un tiers qui détient les actifs, pas l'auto-conservation. Utilisez le type Plateforme crypto pour une plateforme.
- Non couverts : l'usage du compte (personnel ou professionnel), les procurations, la valeur et les versements d'une assurance vie, et l'exemption de certains comptes de paiement en ligne. Lisez la notice du formulaire sur impots.gouv.fr.

## Pour des résultats justes
- Donnez le bon **type** à chaque compte (CTO, PEA, assurance vie…).
- Renseignez la **date d'ouverture** des enveloppes et des comptes à l'étranger, et la **date de clôture** des comptes clos.
- Lisez la zone **Avertissements sur les données** : elle signale les données manquantes ou incohérentes.
- Le préréglage d'export **Fiscal** (Transactions > Exporter) fournit un fichier adapté.
