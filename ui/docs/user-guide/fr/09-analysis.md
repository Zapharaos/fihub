# 9. Analyse du portefeuille (`/dashboard/analysis`)

Indicateurs de performance, de risque et d'allocation, avec les chiffres qui les expliquent. En haut : **Comptes analysés** (tous ou une sélection) et la période (1M, 3M, 6M, YTD, 1A, Tout).

> Ce sont des indicateurs calculés à partir de vos données, pas des conseils en investissement.

## Vue d'ensemble
- KPI : valeur de marché, TWR, XIRR, volatilité, perte maximale, ratio de Sharpe, liquidités, liquidités dormantes.
- **Concentration** : poids de la 1re ligne, des 5 premières, indice HHI, nombre de positions effectives.
- **Allocation réelle vs cible** (barre = poids réel, trait = cible), avec **Modifier les cibles**.
- **Doublons potentiels** : paires de lignes très corrélées, qui apportent peu de diversification.

## Positions
Tableau par actif : **score** (0 à 100), indicateur (**Renforcer ?**, **Conserver**, **Surveiller**, **À revoir**), poids, valeur, TWR, écart vs indice, volatilité, perte max., Sharpe, bêta, tendance. Cliquez sur un score pour son détail.

Le score additionne 5 critères : performance vs indice (35 pts), rendement ajusté du risque (20), concentration (15), tendance (15), baisse depuis le plus haut (15). Un critère non calculable reçoit des points neutres.

## Risque / rendement
Nuage de bulles : volatilité en abscisse, performance (TWR) en ordonnée, taille = poids dans le portefeuille.

## Signaux
Alertes classées par sévérité (Critique, Attention, Positif, Info) : sous/surperformance vs indice, ligne surpondérée, forte baisse, doublon, prise de bénéfices envisageable, liquidités dormantes, écart à l'allocation cible, cours non mis à jour. Le bouton **Simuler la vente** ouvre le simulateur.

**Simulateur de vente** : choisissez le compte et la quantité (ou toute la position) puis **Simuler**. Résultat : produit de cession, frais estimés, prix de revient, plus/moins-value, fiscalité estimée selon l'enveloppe (flat tax, PEA moins/plus de 5 ans, assurance vie moins/plus de 8 ans, PER, PEE…), net après impôts et nouveau poids. Les prélèvements sociaux sont comptés à 18,6 %, ou 17,2 % pour l'assurance vie. Estimation indicative, hors situation fiscale personnelle et sans les anciens taux qui peuvent s'appliquer aux gains d'un PEA ou d'un PEE antérieurs à 2018.

## Rééquilibrage
Indiquez un **apport supplémentaire** éventuel, cochez ou non **Autoriser les ventes**, puis **Calculer**. Fihub propose des mouvements (achat/vente, quantité, montant, impôt estimé, motif) et montre l'écart à la cible avant/après. Les liquidités et l'apport sont utilisés en priorité ; les ventes privilégient l'enveloppe la moins taxée. Des cibles doivent être définies (onglet Réglages).

## Réglages
- **Seuils des signaux** : sous-performance, poids maximal d'une ligne, baisse depuis le plus haut, surperformance, liquidités dormantes, corrélation des doublons ; option **Me notifier des signaux critiques**.
- **Allocation cible** : ajoutez des cibles par dimension (classe d'actifs, pays, devise, actif). La somme par dimension ne peut pas dépasser 100 %.
- **Indice de référence par actif** : remplacez l'indice par défaut d'un actif.

## Comparer (`/dashboard/compare`)
Entrée à part dans le menu, sous Analyses. Deux éléments côte à côte : actifs, comptes ou courtiers de l'ensemble de votre portefeuille, du même type ou non (un ETF et un compte, par exemple). **Chercher un actif que je ne détiens pas** compare avec tout actif trouvé sur Yahoo Finance ou CoinGecko. La sélection et la période sont conservées dans l'adresse de la page : vous pouvez mettre une comparaison en favori.

- **Jours comparés** : seulement les jours de la période avec des données pour les deux : détenu, ou avec un cours connu pour un actif non détenu. La page indique les dates utilisées.
- **Performance** : TWR des deux depuis le premier jour commun. Les apports et retraits n'ont pas d'effet : des éléments de tailles différentes se comparent équitablement.
- **Tableau** : rendement (TWR, XIRR, gain, revenus, frais), risque (volatilité, perte max., Sharpe) et taille (valeur, prix de revient, poids). Deux actifs affichent aussi leur score, leur bêta et leur rendement sur coût ; deux comptes ou courtiers leur part de liquidités, leurs positions et leurs positions effectives. Une coche signale la meilleure valeur quand un sens est préférable.
- **Actif non détenu** : sa valeur et son gain sont simulés, comme si vos apports et retraits sur l'autre élément y avaient été investis aux mêmes dates. Ils ne sont pas disponibles si vous avez retiré plus que ce que valait la simulation. Les dividendes et les frais ne peuvent pas être calculés : sa performance est celle de son cours seul, donc un actif qui verse des dividendes a fait mieux qu'affiché. Avec deux actifs non détenus, seuls le rendement, le risque et la corrélation sont affichés, sur 10 ans au plus (environ 1 an par défaut pour les crypto-actifs).
- **Première comparaison** avec un nouvel actif : ses cours sont téléchargés, ce qui peut prendre quelques secondes. L'actif rejoint la liste partagée des actifs, pas votre portefeuille.
- Les icônes **i** expliquent les indicateurs.
- **Corrélation** : proche de 1, les deux évoluent ensemble et se diversifient peu. Elle demande au moins 20 jours communs.
- **Actifs détenus dans les deux** (deux comptes ou courtiers) : le poids de chaque actif commun des deux côtés au dernier jour comparé, et la part de la valeur investie de la même façon (le plus petit poids de chaque actif, additionné). Deux ETF différents sur le même indice comptent comme des actifs différents.
